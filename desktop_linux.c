//go:build linux && cgo

#include "desktop.h"
#include <gtk/gtk.h>
#include <gdk/gdkx.h>
#include <X11/Xutil.h>
#include <string.h>

static GtkClipboard *board;
static guint generation;
typedef struct {
    guint generation;
    char *source;
} Request;

static void release_request(Request *r) {
    g_free(r->source);
    g_free(r);
}

// X11 exposes the selection owner, which may be a clipboard manager.
// Never guess from focus or collect a window title.
static char *owner_class(GdkWindow *window) {
    if (!window || !GDK_IS_X11_WINDOW(window)) return NULL;
    GdkDisplay *display = gdk_window_get_display(window);
    XClassHint hint = {0};
    gdk_x11_display_error_trap_push(display);
    Status ok = XGetClassHint(GDK_DISPLAY_XDISPLAY(display),
                              GDK_WINDOW_XID(window), &hint);
    gdk_x11_display_error_trap_pop_ignored(display);
    char *name = ok && hint.res_class ? g_strndup(hint.res_class, 180) : NULL;
    if (hint.res_class) XFree(hint.res_class);
    if (hint.res_name) XFree(hint.res_name);
    return name;
}

static void got_text(GtkClipboard *cb, const gchar *text, gpointer user) {
    Request *r = user;
    if (text && generation == r->generation) {
        gsize length = strnlen(text, 1048577);
        if (length <= 1048576) receiveClip((void *)text, length, 0, r->source);
    }
    release_request(r);
}

static void got_png(GtkClipboard *cb, GtkSelectionData *value, gpointer user) {
    Request *r = user;
    if (generation == r->generation)
        receiveClip((void *)gtk_selection_data_get_data(value),
                    gtk_selection_data_get_length(value), 1, r->source);
    release_request(r);
}

static void got_targets(GtkClipboard *cb, GdkAtom *atoms, gint count, gpointer user) {
    Request *r = user;
    if (generation != r->generation || !atoms || count <= 0) {
        release_request(r);
        return;
    }
    gboolean png = FALSE;
    for (int i = 0; i < count; i++) {
        char *name = gdk_atom_name(atoms[i]);
        gboolean skip = g_strcmp0(name, "text/uri-list") == 0 ||
            g_strcmp0(name, "x-special/gnome-copied-files") == 0 ||
            g_strcmp0(name, "x-kde-passwordManagerHint") == 0 ||
            g_strcmp0(name, "application/x-castorice-internal") == 0;
        if (g_strcmp0(name, "image/png") == 0) png = TRUE;
        g_free(name);
        if (skip) { release_request(r); return; }
    }
    if (png)
        gtk_clipboard_request_contents(cb, gdk_atom_intern_static_string("image/png"), got_png, r);
    else if (gtk_targets_include_text(atoms, count))
        gtk_clipboard_request_text(cb, got_text, r);
    else release_request(r);
}

static void changed(GtkClipboard *cb, GdkEventOwnerChange *event, gpointer unused) {
    generation++;
    if (event->reason != GDK_OWNER_CHANGE_NEW_OWNER) return;
    Request *r = g_new0(Request, 1);
    r->generation = generation;
    r->source = owner_class(event->owner);
    gtk_clipboard_request_targets(cb, got_targets, r);
}

typedef struct {
    unsigned long long serial;
    guint8 *data;
    gint size, picture;
} Write;

static void provide(GtkClipboard *cb, GtkSelectionData *dest, guint type, gpointer user) {
    Write *w = user;
    GdkAtom target = gtk_selection_data_get_target(dest);
    // GTK 3 maps Wayland text/plain to STRING, whose default conversion
    // escapes non-Latin characters. Preserve X11's legacy STRING encoding.
    if (type == 2)
        gtk_selection_data_set(dest, target, 8, (const guchar *)"1", 1);
    else if (type == 1 || target == gdk_atom_intern_static_string("text/plain") ||
             target == gdk_atom_intern_static_string("text/plain;charset=utf-8") ||
             target == gdk_atom_intern_static_string("UTF8_STRING") ||
             (target == GDK_TARGET_STRING && !GDK_IS_X11_DISPLAY(gtk_clipboard_get_display(cb))))
        gtk_selection_data_set(dest, target, 8, w->data, w->size);
    else
        gtk_selection_data_set_text(dest, (char *)w->data, w->size);
}
static void release_write(GtkClipboard *cb, gpointer user) {
    Write *w = user;
    g_free(w->data);
    g_free(w);
}
static gboolean write_on_main(gpointer user) {
    Write *w = user;
    unsigned long long serial = w->serial;
    GtkTargetList *targets = gtk_target_list_new(NULL, 0);
    if (w->picture) gtk_target_list_add(targets, gdk_atom_intern_static_string("image/png"), 0, 1);
    else gtk_target_list_add_text_targets(targets, 0);
    gtk_target_list_add(targets, gdk_atom_intern_static_string("application/x-castorice-internal"), 0, 2);
    gint n;
    GtkTargetEntry *entries = gtk_target_table_new_from_list(targets, &n);
    gboolean ok = board && gtk_clipboard_set_with_data(board, entries, n, provide, release_write, w);
    if (!ok) release_write(NULL, w);
    else gtk_clipboard_set_can_store(board, entries, n-1);
    gtk_target_table_free(entries, n);
    gtk_target_list_unref(targets);
    copyCompleted(serial, ok);
    return G_SOURCE_REMOVE;
}
void putClip(unsigned long long serial, void *data, int size, int picture) {
    Write *w = g_new0(Write, 1);
    w->serial = serial;
    w->data = g_memdup2(data, size);
    w->size = size;
    w->picture = picture;
    g_idle_add(write_on_main, w);
}

// GtkStatusIcon is available in GTK 3 on desktops with an XEmbed tray.
// Report actual embedding so that an invisible icon cannot strand the app.
G_GNUC_BEGIN_IGNORE_DEPRECATIONS
static void tray_status(GtkStatusIcon *icon, GParamSpec *pspec, gpointer user) {
    trayEvent(gtk_status_icon_is_embedded(icon) ? 1 : 0);
}
static void tray_action(gpointer widget, gpointer action) { trayEvent(GPOINTER_TO_INT(action)); }
static void tray_popup(GtkStatusIcon *icon, guint button, guint time, GtkMenu *menu) {
    gtk_menu_popup(menu, NULL, NULL, gtk_status_icon_position_menu, icon, button, time);
}
static gboolean init_desktop(gpointer unused) {
    board = gtk_clipboard_get(GDK_SELECTION_CLIPBOARD);
    g_signal_connect(board, "owner-change", G_CALLBACK(changed), NULL);
    // GtkStatusIcon requires XEmbed. Other backends must close normally.
    if (!GDK_IS_X11_DISPLAY(gtk_clipboard_get_display(board))) {
        trayEvent(0);
        return G_SOURCE_REMOVE;
    }
    GtkStatusIcon *icon = gtk_status_icon_new_from_icon_name("edit-paste");
    gtk_status_icon_set_tooltip_text(icon,"Castorice-Clipboard");
    g_signal_connect(icon, "notify::embedded", G_CALLBACK(tray_status), NULL);
    g_signal_connect(icon, "activate", G_CALLBACK(tray_action), GINT_TO_POINTER(2));
    GtkWidget *menu = gtk_menu_new();
    for (int i=2; i<=3; i++) {
        GtkWidget *item = gtk_menu_item_new_with_label(i == 2 ? "打开窗口" : "退出应用");
        g_signal_connect(item, "activate", G_CALLBACK(tray_action), GINT_TO_POINTER(i));
        gtk_menu_shell_append(GTK_MENU_SHELL(menu),item);
    }
    gtk_widget_show_all(menu);
    g_signal_connect(icon, "popup-menu", G_CALLBACK(tray_popup), menu);
    tray_status(icon,NULL,NULL);
    return G_SOURCE_REMOVE;
}
G_GNUC_END_IGNORE_DEPRECATIONS
void startDesktop(void) { g_idle_add(init_desktop, NULL); }
