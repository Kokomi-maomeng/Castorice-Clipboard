#ifndef CASTORICE_DESKTOP_H
#define CASTORICE_DESKTOP_H
void startDesktop(void);
void putClip(unsigned long long serial, void *data, int size, int picture);
extern void receiveClip(void *data, int size, int picture, char *source);
extern void trayEvent(int event);
extern void copyCompleted(unsigned long long serial, int success);
#endif
