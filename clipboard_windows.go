package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"runtime"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfBitmap      = 2
	cfDIBV5       = 17
	cfUnicodeText = 13
	cfFileDrop    = 15
	wmUpdate      = 0x031D
	wmCopy        = 0x8001
	wmStop        = 0x8002
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	createWindow       = user32.NewProc("CreateWindowExW")
	destroyWindow      = user32.NewProc("DestroyWindow")
	getMessage         = user32.NewProc("GetMessageW")
	peekMessage        = user32.NewProc("PeekMessageW")
	dispatchMessage    = user32.NewProc("DispatchMessageW")
	postMessage        = user32.NewProc("PostMessageW")
	addListener        = user32.NewProc("AddClipboardFormatListener")
	removeListener     = user32.NewProc("RemoveClipboardFormatListener")
	clipboardSequence  = user32.NewProc("GetClipboardSequenceNumber")
	clipboardOwner     = user32.NewProc("GetClipboardOwner")
	openClipboard      = user32.NewProc("OpenClipboard")
	closeClipboard     = user32.NewProc("CloseClipboard")
	emptyClipboard     = user32.NewProc("EmptyClipboard")
	getClipboard       = user32.NewProc("GetClipboardData")
	setClipboard       = user32.NewProc("SetClipboardData")
	hasClipboardFormat = user32.NewProc("IsClipboardFormatAvailable")
	registerFormat     = user32.NewProc("RegisterClipboardFormatW")
	getDC              = user32.NewProc("GetDC")
	releaseDC          = user32.NewProc("ReleaseDC")
	globalAlloc        = kernel32.NewProc("GlobalAlloc")
	globalSize         = kernel32.NewProc("GlobalSize")
	globalLock         = kernel32.NewProc("GlobalLock")
	globalUnlock       = kernel32.NewProc("GlobalUnlock")
	globalFree         = kernel32.NewProc("GlobalFree")
	moveMemory         = kernel32.NewProc("RtlMoveMemory")
	getObject          = gdi32.NewProc("GetObjectW")
	getDIBits          = gdi32.NewProc("GetDIBits")
)

type windowMessage struct {
	window         uintptr
	id             uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type copyRequest struct {
	item  clip
	reply chan error
}

type clipboard struct {
	window                                                           uintptr
	copyMu                                                           sync.Mutex
	requests                                                         chan copyRequest
	done                                                             chan struct{}
	png, exclude, includeHistory, fileDescriptor, fileDescriptorANSI uintptr
}

func startClipboard(capture func(clip), report func(error)) (*clipboard, error) {
	c := &clipboard{requests: make(chan copyRequest, 1), done: make(chan struct{})}
	ready := make(chan error, 1)
	go c.listen(ready, capture, report)
	if err := <-ready; err != nil {
		return nil, err
	}
	return c, nil
}

func (c *clipboard) listen(ready chan<- error, capture func(clip), report func(error)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	class, _ := windows.UTF16PtrFromString("STATIC")
	window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if window == 0 {
		ready <- fmt.Errorf("创建剪贴板监听窗口失败: %w", err)
		return
	}
	c.window = window
	defer destroyWindow.Call(window)
	c.png = clipboardFormat("PNG")
	c.exclude = clipboardFormat("ExcludeClipboardContentFromMonitorProcessing")
	c.includeHistory = clipboardFormat("CanIncludeInClipboardHistory")
	c.fileDescriptor = clipboardFormat("FileGroupDescriptorW")
	c.fileDescriptorANSI = clipboardFormat("FileGroupDescriptor")
	ok, _, err := addListener.Call(window)
	if ok == 0 {
		ready <- fmt.Errorf("无法监听剪贴板: %w", err)
		return
	}
	defer removeListener.Call(window)
	ready <- nil
	var lastSequence uintptr
	for {
		var message windowMessage
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			if int32(result) < 0 {
				report(fmt.Errorf("剪贴板监听已停止: %w", err))
			}
			return
		}
		switch message.id {
		case wmStop:
			return
		case wmCopy:
			select {
			case request := <-c.requests:
				request.reply <- c.write(request.item)
			default:
			}
		case wmUpdate:
			item, sequence, err := c.read(lastSequence)
			if err != nil {
				report(err)
				continue
			}
			lastSequence = sequence
			if item.Kind != "" {
				capture(item)
			}
		default:
			dispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
		}
	}
}

func (c *clipboard) close() {
	postMessage.Call(c.window, wmStop, 0, 0)
	<-c.done
}

func (c *clipboard) copy(item clip) error {
	c.copyMu.Lock()
	defer c.copyMu.Unlock()
	request := copyRequest{item: item, reply: make(chan error, 1)}
	select {
	case c.requests <- request:
	case <-c.done:
		return errors.New("剪贴板监听已停止")
	}
	if ok, _, err := postMessage.Call(c.window, wmCopy, 0, 0); ok == 0 {
		<-c.requests
		return err
	}
	select {
	case err := <-request.reply:
		return err
	case <-c.done:
		return errors.New("剪贴板监听已停止")
	}
}

func clipboardFormat(name string) uintptr {
	value, _ := windows.UTF16PtrFromString(name)
	format, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(value)))
	return format
}

func available(format uintptr) bool {
	if format == 0 {
		return false
	}
	ok, _, _ := hasClipboardFormat.Call(format)
	return ok != 0
}

func (c *clipboard) open() error {
	for attempt := 0; attempt < 10; attempt++ {
		ok, _, err := openClipboard.Call(c.window)
		if ok != 0 {
			return nil
		}
		if attempt == 9 {
			return fmt.Errorf("剪贴板暂时被其他应用占用: %w", err)
		}
		// EmptyClipboard can send WM_DESTROYCLIPBOARD to this window
		// while the writer holds the clipboard open.
		var pending windowMessage
		peekMessage.Call(uintptr(unsafe.Pointer(&pending)), 0, 0, 0, 0)
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func readClipboardMemory(format uintptr, limit int) []byte {
	if !available(format) {
		return nil
	}
	handle, _, _ := getClipboard.Call(format)
	if handle == 0 {
		return nil
	}
	size, _, _ := globalSize.Call(handle)
	if size == 0 || size > uintptr(limit) {
		return nil
	}
	ptr, _, _ := globalLock.Call(handle)
	if ptr == 0 {
		return nil
	}
	defer globalUnlock.Call(handle)
	data := make([]byte, int(size))
	moveMemory.Call(uintptr(unsafe.Pointer(&data[0])), ptr, size)
	return data
}

func (c *clipboard) read(previous uintptr) (clip, uintptr, error) {
	sequence, _, _ := clipboardSequence.Call()
	if sequence != 0 && sequence == previous {
		return clip{}, previous, nil
	}
	if owner, _, _ := clipboardOwner.Call(); owner == c.window {
		return clip{}, sequence, nil
	}
	if err := c.open(); err != nil {
		return clip{}, previous, err
	}
	finish, sequence := c.snapshot(previous)
	if finish == nil {
		return clip{}, sequence, nil
	}
	return finish(), sequence, nil
}

func (c *clipboard) snapshot(previous uintptr) (func() clip, uintptr) {
	defer closeClipboard.Call()
	sequence, _, _ := clipboardSequence.Call()
	owner, _, _ := clipboardOwner.Call()
	if (sequence != 0 && sequence == previous) || owner == c.window || available(c.exclude) ||
		available(cfFileDrop) || available(c.fileDescriptor) || available(c.fileDescriptorANSI) {
		return nil, sequence
	}
	if policy := readClipboardMemory(c.includeHistory, 16); len(policy) >= 4 && binary.LittleEndian.Uint32(policy) == 0 {
		return nil, sequence
	}
	finish := c.readContent()
	// Delayed rendering can change the sequence during GetClipboardData.
	sequence, _, _ = clipboardSequence.Call()
	if finish == nil {
		return nil, sequence
	}
	return func() clip {
		item := finish()
		item.Source = sourceForWindow(owner)
		return item
	}, sequence
}

func (c *clipboard) readContent() func() clip {
	if data := readClipboardMemory(c.png, maxImageBytes); len(data) > 0 {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err == nil && validDimensions(cfg.Width, cfg.Height) {
			return func() clip {
				if _, err := png.Decode(bytes.NewReader(data)); err != nil {
					return clip{}
				}
				return clip{Kind: "image", Data: data, Width: cfg.Width, Height: cfg.Height}
			}
		}
	}
	if available(cfBitmap) {
		bitmap, _, _ := getClipboard.Call(cfBitmap)
		if img := readBitmap(bitmap); img != nil {
			return func() clip {
				buf := &imageBuffer{}
				encoder := png.Encoder{CompressionLevel: png.BestSpeed}
				if err := encoder.Encode(buf, img); err != nil {
					return clip{}
				}
				return clip{Kind: "image", Data: buf.Bytes(), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}
			}
		}
	}
	raw := readClipboardMemory(cfUnicodeText, 2*maxTextBytes+64)
	if len(raw) < 2 {
		return nil
	}
	return func() clip { return decodeText(raw) }
}

func decodeText(raw []byte) clip {
	units := make([]uint16, 0, len(raw)/2)
	for index := 0; index+1 < len(raw); index += 2 {
		unit := binary.LittleEndian.Uint16(raw[index:])
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	data := []byte(string(utf16.Decode(units)))
	if len(data) == 0 || len(data) > maxTextBytes {
		return clip{}
	}
	return clip{Kind: "text", Data: data}
}

type imageBuffer struct{ bytes.Buffer }

func (b *imageBuffer) Write(data []byte) (int, error) {
	if len(data) > maxImageBytes-b.Len() {
		return 0, errors.New("图片超过 16 MiB")
	}
	return b.Buffer.Write(data)
}

type winBitmap struct {
	kind, width, height, stride int32
	planes, bitsPixel           uint16
	pixels                      uintptr
}

func readBitmap(handle uintptr) *image.NRGBA {
	if handle == 0 {
		return nil
	}
	var bitmap winBitmap
	ok, _, _ := getObject.Call(handle, unsafe.Sizeof(bitmap), uintptr(unsafe.Pointer(&bitmap)))
	width, height := int(bitmap.width), int(bitmap.height)
	if ok == 0 || !validDimensions(width, height) {
		return nil
	}
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer releaseDC.Call(0, dc)
	// Request a top-down, 32-bit BI_RGB bitmap. GDI treats the high byte as padding.
	info := [40]byte{}
	binary.LittleEndian.PutUint32(info[0:], 40)
	binary.LittleEndian.PutUint32(info[4:], uint32(width))
	binary.LittleEndian.PutUint32(info[8:], uint32(-height))
	binary.LittleEndian.PutUint16(info[12:], 1)
	binary.LittleEndian.PutUint16(info[14:], 32)
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	lines, _, _ := getDIBits.Call(dc, handle, 0, uintptr(height), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&info[0])), 0)
	if int(lines) != height {
		return nil
	}
	for index := 0; index < len(img.Pix); index += 4 {
		img.Pix[index], img.Pix[index+2] = img.Pix[index+2], img.Pix[index]
		img.Pix[index+3] = 255
	}
	return img
}

func (c *clipboard) write(item clip) error {
	var format uintptr = cfUnicodeText
	var data []byte
	if item.Kind == "text" {
		units := utf16.Encode([]rune(string(item.Data)))
		data = make([]byte, 2*(len(units)+1))
		for index, unit := range units {
			binary.LittleEndian.PutUint16(data[index*2:], unit)
		}
	} else {
		cfg, err := png.DecodeConfig(bytes.NewReader(item.Data))
		if err != nil || !validDimensions(cfg.Width, cfg.Height) || len(item.Data) > maxImageBytes {
			return errors.New("图片无效或超过大小限制")
		}
		img, err := png.Decode(bytes.NewReader(item.Data))
		if err != nil {
			return err
		}
		format, data = cfDIBV5, bitmapV5(img)
	}
	handle, err := allocateClipboardMemory(data)
	if err != nil {
		return err
	}
	defer func() {
		if handle != 0 {
			globalFree.Call(handle)
		}
	}()
	if err := c.open(); err != nil {
		return err
	}
	defer closeClipboard.Call()
	if ok, _, err := emptyClipboard.Call(); ok == 0 {
		return err
	}
	if ok, _, err := setClipboard.Call(format, handle); ok == 0 {
		return err
	}
	handle = 0
	if item.Kind == "image" && c.png != 0 {
		if pngHandle, err := allocateClipboardMemory(item.Data); err == nil {
			if ok, _, _ := setClipboard.Call(c.png, pngHandle); ok == 0 {
				globalFree.Call(pngHandle)
			}
		}
	}
	return nil
}

func allocateClipboardMemory(data []byte) (uintptr, error) {
	handle, _, err := globalAlloc.Call(2, uintptr(len(data))) // GMEM_MOVEABLE
	if handle == 0 {
		return 0, err
	}
	ptr, _, err := globalLock.Call(handle)
	if ptr == 0 {
		globalFree.Call(handle)
		return 0, err
	}
	moveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	globalUnlock.Call(handle)
	return handle, nil
}

func bitmapV5(img image.Image) []byte {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	data := make([]byte, 124+4*width*height)
	binary.LittleEndian.PutUint32(data[0:], 124)
	binary.LittleEndian.PutUint32(data[4:], uint32(width))
	binary.LittleEndian.PutUint32(data[8:], uint32(-height))
	binary.LittleEndian.PutUint16(data[12:], 1)
	binary.LittleEndian.PutUint16(data[14:], 32)
	binary.LittleEndian.PutUint32(data[16:], 3) // BI_BITFIELDS
	binary.LittleEndian.PutUint32(data[20:], uint32(len(data)-124))
	binary.LittleEndian.PutUint32(data[40:], 0x00ff0000)
	binary.LittleEndian.PutUint32(data[44:], 0x0000ff00)
	binary.LittleEndian.PutUint32(data[48:], 0x000000ff)
	binary.LittleEndian.PutUint32(data[52:], 0xff000000)
	binary.LittleEndian.PutUint32(data[56:], 0x73524742) // LCS_sRGB
	binary.LittleEndian.PutUint32(data[108:], 4)         // LCS_GM_IMAGES
	pixels := &image.NRGBA{Pix: data[124:], Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	draw.Draw(pixels, pixels.Rect, img, img.Bounds().Min, draw.Src)
	for index := 0; index < len(pixels.Pix); index += 4 {
		pixels.Pix[index], pixels.Pix[index+2] = pixels.Pix[index+2], pixels.Pix[index]
	}
	return data
}
