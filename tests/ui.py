"""Run with Python and Playwright. All page resources and data are synthetic and local."""
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect
import argparse

root = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("--engine", default="chromium", choices=("chromium", "webkit", "firefox"))
parser.add_argument("--screenshots", type=Path)
args = parser.parse_args()

def serve(route):
    path = urlsplit(route.request.url).path[1:]
    if path.startswith(("preview/","thumb/")):
        # A synthetic graph and palette board stand in for copied screenshots.
        idx = int(path.split("demo")[-1])
        a,b,c = [("#497b72","#94cdb9","#edf6f1"),("#a96246","#f8cbaa","#fff4ea"),("#655395","#b6a1ec","#f0eaff")][idx%3]
        if idx%2 or idx==8:
            illustration = "".join(f'<rect x="{80+i*184}" y="136" width="169" height="286" rx="20" fill="{color}"/>' for i,color in enumerate(["#4F4676","#8571A3","#CE9EAD","#F6C498","#F2E0CE"]))
        else:
            illustration = f'<path d="M80 387L200 289L305 330L405 225L540 249L690 142L799 177L940 88L940 455H80Z" fill="{b}"/><path d="M80 412L211 361L300 384L449 305L556 330L697 248L800 309L940 204L940 455H80Z" fill="{a}"/>'
        data=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 576" width="1024" height="576"><rect width="1024" height="576" fill="{c}"/><rect x="80" y="70" width="233" height="25" rx="12" fill="{a}"/><rect x="80" y="481" width="864" height="6" rx="3" fill="{b}"/>{illustration}</svg>'
        route.fulfill(body=data,content_type="image/svg+xml")
    elif path in {"index.html", "lists.js", "app.js", "ui.js", "range.js", "settings.js", "styles.css", "dialogs.css"}:
        route.fulfill(path=root / "frontend" / path)
    else:
        route.abort()

with sync_playwright() as pw:
    browser = getattr(pw, args.engine).launch()
    p = browser.new_page(viewport={"width": 1120, "height": 750}, locale="zh-CN")
    p.set_default_timeout(25000 if args.engine == "webkit" else 10000)
    errors = []
    p.on("pageerror", lambda e: errors.append(str(e)))
    p.on("console", lambda m: print(m.text[:160]) if m.type == "error" else None)
    p.route("**/*", serve)
    version = (root / "VERSION").read_text(encoding="utf-8").strip()
    fixture = (root / "tests/fixture.js").read_text(encoding="utf-8")
    p.add_init_script(f"window.fixtureVersion = {version!r};\n" + fixture)
    p.goto("https://clipboard.test/index.html")
    def snap(name):
        p.mouse.move(2, 2)
        p.wait_for_timeout(320)
        if args.screenshots:
            args.screenshots.mkdir(exist_ok=True, parents=True)
            p.screenshot(path=args.screenshots / (name + ".png"))
    def click(sel):
        p.locator(sel).first.click()
    def select(field, value):
        click("#"+field+"-choice")
        click(f'#choices button[data-value="{value}"]')
    def theme():
        click("#settings")
        click("#theme-group")
        click(".nested section:first-child button")
        click(".nested section:nth-child(2) button")
    def wait_close():
        p.wait_for_selector("dialog[open]", state="hidden")
    def fits(*selectors):
        for sel in selectors:
            el = p.locator(sel).first
            assert el.evaluate("e=>e.scrollWidth <= e.clientWidth + 1"), (sel, p.viewport_size)
    if errors:
        raise AssertionError(errors)
    expect(p.locator(".row")).to_have_count(100)
    snap("workspace")
    assert p.locator("#more,#appearance").count()==0
    assert p.locator("select:visible").count()==0
    assert p.locator(".thumbnail").first.evaluate("e=>e.complete && e.naturalWidth>0")
    fits(".toolbar", "#pagination", ".detail-actions", ".preview .panel-head")
    assert p.locator(".history").bounding_box()["width"] == p.locator(".preview").bounding_box()["width"]
    assert p.evaluate("()=>[59,60,3599,3600,86399,86400,31536000].map(s=>relative('2000-01-01T00:00:00Z',Date.parse('2000-01-01T00:00:00Z')+s*1000))") == ["59秒前","1分钟前","59分钟前","1小时前","23小时前","1天前","1年前"]
    click("#timestamp")
    expect(p.locator("#pop")).to_contain_text("前")
    expect(p.locator("#pop small")).to_have_count(0)
    click("#source")
    expect(p.locator("#pop")).to_contain_text("Notes")
    click(".row:nth-child(3) .row-copy")
    assert p.evaluate("lastCopied") == "demo2"
    expect(p.locator("#detail-content")).to_contain_text("产品评审")
    click(".row:nth-child(3) .select")
    p.locator("#detail-content img").click(button="right")
    expect(p.locator("#pop button")).to_have_count(6)
    click("#pop button:nth-child(3)")
    assert p.evaluate("viewed") == "demo2"
    p.locator(".row:nth-child(3)").click(button="right")
    click("#pop button:nth-child(5)")
    expect(p.locator(".row:nth-child(3) [href='#i-pin']")).to_have_count(1)
    expect(p.locator("#pinned")).to_have_attribute("aria-pressed","true")
    click("#pinned")
    expect(p.locator("#pinned")).to_have_attribute("aria-pressed","false")
    click("#favorite")
    click("[data-kind=favorite]")
    expect(p.locator(".row")).to_have_count(4)
    click("[data-kind='']")
    select("page-size","200")
    expect(p.locator(".row")).to_have_count(200)
    p.locator("#jump").fill("5")
    p.locator("#jump").press("Enter")
    expect(p.locator(".row")).to_have_count(57)
    click("#find")
    expect(p.locator("#search")).to_be_focused()
    p.locator("#search").fill("end of message")
    expect(p.locator(".row")).to_have_count(1)
    expect(p.locator("#detail-content")).to_contain_text("end of message")
    snap("search")
    p.keyboard.press("Escape")
    expect(p.locator("#find")).to_have_attribute("aria-expanded","false")
    expect(p.locator(".row")).to_have_count(200)
    click("#range")
    click("#year-choice")
    p.keyboard.press("Escape")
    expect(p.locator("#range-dialog")).to_be_visible()
    click("#month-choice")
    p.keyboard.press("Enter")
    click("#to")
    click("#from")
    snap("range")
    p.locator("#hours").fill("16")
    p.locator("#minutes").fill("30")
    click("#one-minute")
    click("#apply-range")
    wait_close()
    expect(p.locator(".row")).to_have_count(1)
    click("#range-clear")
    theme()
    expect(p.locator("#version")).to_have_text("v"+version)
    snap("theme")
    assert p.locator("#settings-dialog").evaluate("e=>e.getBoundingClientRect().bottom<=innerHeight")
    click('input[name=theme][value=dark]')
    click('input[name=color][value=blue]')
    snap("dark")
    click("#save")
    wait_close()
    expect(p.locator("html")).to_have_class("dark")
    p.wait_for_selector("#snackbar",state="hidden")
    snap("workspace-dark")
    click("#settings")
    click("#github")
    assert p.evaluate("projectLink")=="github"
    click("#license")
    assert p.evaluate("projectLink")=="license"
    click("#retention-group")
    click("#startup-group")
    snap("settings")
    click("#age-on")
    p.locator("#age").fill("99999999")
    expect(p.locator("#save")).to_be_disabled()
    p.locator("#age").fill("2")
    click("[data-unit=month]")
    click("#count-choice")
    snap("choices")
    assert p.locator("#choices").bounding_box()["width"] <= p.locator("#count-choice").bounding_box()["width"]+1
    p.keyboard.press("End")
    p.keyboard.press("Enter")
    p.locator("#custom-count").fill("99999999")
    expect(p.locator("#save")).to_be_disabled()
    p.locator("#custom-count").fill("1")
    snap("retention")
    click("#save")
    expect(p.locator("#confirm")).to_be_visible()
    click("#confirm [data-close]")
    p.wait_for_selector("#confirm", state="hidden")
    click("#settings-dialog [data-close]")
    wait_close()
    p.keyboard.press("Control+f")
    p.locator("#search").fill("找不到内容")
    expect(p.locator(".row")).to_have_count(0)
    snap("empty")
    click("#reset-filters")
    expect(p.locator(".row")).to_have_count(200)
    click("[data-kind=image]")
    expect(p.locator(".gallery")).to_be_visible()
    snap("gallery")
    assert p.locator(".gallery .row").first.evaluate("e=>e.scrollHeight<=e.clientHeight+1 && e.clientHeight>150")
    click("[data-kind=split]")
    expect(p.locator("#companion")).to_be_visible()
    expect(p.locator(".preview")).not_to_be_visible()
    click("#history-list .card-time")
    expect(p.locator("#history-list .card-time").first).to_contain_text("前")
    click("#history-list .card-time")
    snap("split")
    select("page-size","50")
    select("text-page-size","50")
    for field in ("jump","text-jump"):
        p.locator("#"+field).fill("2")
        p.locator("#"+field).press("Enter")
    def offsets():
        return p.evaluate("()=>[primary,companion].map(l=>[l.page,l.list.scrollTop])")
    p.evaluate("()=>{primary.list.scrollTop=250;companion.list.scrollTop=164}")
    p.wait_for_timeout(120)
    previous=offsets()
    assert previous==[[2,250],[2,164]],previous
    click("#history-list .row:nth-child(2) .select")
    expect(p.locator(".preview-right #dismiss")).to_be_visible()
    snap("split-image")
    click("#dismiss")
    assert offsets()==previous,offsets()
    click("#text-history-list .row:nth-child(4) .select")
    expect(p.locator(".preview-left pre")).to_be_visible()
    p.keyboard.press("Escape")
    assert offsets()==previous,offsets()
    click("#find")
    p.locator("#search").fill("end of message")
    expect(p.locator("#text-history-list .row")).to_have_count(1)
    assert offsets()[0]==previous[0]
    click("#search-close")
    expect(p.locator("#text-history-list .row")).to_have_count(50)
    click("[data-kind=text]")
    click("#history-list .row:nth-child(3) .select")
    click("[data-kind='']")
    expect(p.locator(".active.row")).to_have_count(1)
    assert p.locator(".row .type").first.evaluate("e=>e.getAnimations().length===0")
    # Return a slow first request after a newer one, with an image first in All.
    assert p.evaluate("""async () => {
      const original=api.List
      try {
        api.List=async q=>{
          const result=await original(q)
          if(q.kind==='favorite') await new Promise(resolve=>setTimeout(resolve,100))
          if(!q.kind)result.items.sort((a,b)=>Number(b.kind==='image')-Number(a.kind==='image'))
          return result
        }
        filter('text')
        await refresh({reset:true})
        const old=primary.rows.get(state.selected)
        const slow=refreshAfter('favorite')
        const latest=refreshAfter('')
        await Promise.all([slow,latest])
        function refreshAfter(kind){filter(kind);return refresh({reset:true})}
        return old.isConnected&&!old.matches('.active')&&!old.querySelector('.type').getAnimations().length &&
          document.querySelector('.active.row')===primary.list.firstElementChild&&current.kind==='image'
      } finally {api.List=original}
    }""")
    # Repeated switches never retain hidden rows and do not request all full-size images.
    assert p.evaluate("""async () => {
      for (const k of ['image','text','split','','favorite','text','','split','image','text','']) {
        filter(k);await refresh({reset:true})
        if (k!=='split' && companion.rows.size) return false
        if (primary.rows.size!==primary.items.length) return false
      }
      return true
    }""")
    select("page-size","500")
    expect(p.locator("#history-list .row")).to_have_count(500)
    assert p.locator(".thumbnail[src]").count()<20
    p.evaluate("suspend()")
    assert not p.locator(".thumbnail[src]").count()
    p.evaluate("resume()")
    expect(p.locator("#detail-content pre")).to_be_visible()
    select("page-size","100")
    for w,h in ((970,620),(790,570),(755,570),(620,570)):
        p.set_viewport_size({"width":w,"height":h})
        snap("size-"+str(w))
        fits(".toolbar","#pagination")
        if p.locator(".preview").is_visible():
            fits(".detail-actions",".preview .panel-head")
    click("[data-kind=split]")
    snap("split-small")
    fits("#text-pagination","#pagination",".card-head")
    click("#find")
    p.wait_for_timeout(300)
    assert abs(p.locator("#search-box").evaluate("e=>e.getBoundingClientRect().left+e.clientWidth/2")-310)<2
    click("#search-close")
    p.evaluate("zoomTo(140)")
    snap("split-zoom")
    fits(".toolbar","#text-pagination","#pagination",".card-head")
    p.evaluate("zoomTo(100)")
    click(".select")
    expect(p.locator("#dismiss")).to_be_visible()
    click("#dismiss")
    click("[data-kind='']")
    click(".select")
    expect(p.locator("#back")).to_be_visible()
    click("#back")
    click("#range")
    snap("range-small")
    fits("#range-dialog .dialog-body")
    p.keyboard.press("Escape")
    wait_close()
    theme()
    snap("theme-small")
    fits("#settings-dialog footer")
    click("#theme-group")
    click("#retention-group")
    select("count","30000")
    click("#startup-group")
    snap("settings-small")
    fits(".field",".line","#count-choice")
    p.keyboard.press("Escape")
    wait_close()
    p.emulate_media(reduced_motion="reduce")
    click("#settings")
    p.keyboard.press("Escape")
    wait_close()
    click("[data-kind=split]")
    expect(p.locator(".split")).to_be_visible()
    click("#text-history-list .select")
    expect(p.locator(".preview-left")).to_be_visible()
    click("#delete")
    click("#confirm-ok")
    wait_close()
    expect(p.locator(".preview")).not_to_be_visible()
    assert not errors, errors
    browser.close()
    print(args.engine,"UI checks passed")
