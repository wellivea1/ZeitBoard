package tray

import (
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"non24.app/desktop/platform/menu"
)

// The icon beside the clock is a StatusNotifierItem: ZeitBoard describes it on
// the session's message bus, and the panel draws it. Not every desktop has such
// a panel. GNOME needs an extension, which Ubuntu brings, so whether one is
// there is asked and then watched. Notices go over the same bus and need no icon.
const (
	itemPath      = dbus.ObjectPath("/StatusNotifierItem")
	itemInterface = "org.kde.StatusNotifierItem"

	watcherName      = "org.kde.StatusNotifierWatcher"
	watcherPath      = dbus.ObjectPath("/StatusNotifierWatcher")
	watcherInterface = "org.kde.StatusNotifierWatcher"

	notices               = "org.freedesktop.Notifications"
	noticesPath           = dbus.ObjectPath("/org/freedesktop/Notifications")
	noticesExpireByItself = int32(-1)

	busName = "org.freedesktop.DBus"
)

type panelController struct {
	icon []byte

	mu        sync.Mutex
	bus       *dbus.Conn
	name      string
	callbacks Callbacks
	shown     bool
	told      bool
	done      chan struct{}
}

func newPlatformController(icon []byte) Controller { return &panelController{icon: icon} }

// Start describes the icon and offers it to the panel. Without a message bus
// there is neither an icon nor a notice.
func (c *panelController) Start(callbacks Callbacks) error {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotificationsUnavailable, err)
	}
	c.mu.Lock()
	c.bus, c.callbacks, c.done = bus, callbacks, make(chan struct{})
	c.name = fmt.Sprintf("%s-%d-1", itemInterface, os.Getpid())
	c.mu.Unlock()
	if err := c.describe(bus); err != nil {
		_ = bus.Close()
		return err
	}
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchInterface(busName), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcherName)},
		{dbus.WithMatchInterface(watcherInterface)},
	} {
		if err := bus.AddMatchSignal(match...); err != nil {
			_ = bus.Close()
			return err
		}
	}
	c.offer()
	go c.watch(signals)
	return nil
}

func (c *panelController) describe(bus *dbus.Conn) error {
	pictures, err := iconPixels(c.icon, 20, 64)
	if err != nil {
		return err
	}
	item := panelItem{c}
	if err := bus.Export(item, itemPath, itemInterface); err != nil {
		return err
	}
	if err := bus.Export(panelMenu{c}, menuPath, menuInterface); err != nil {
		return err
	}
	fixed := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitConst} }
	properties, err := prop.Export(bus, itemPath, prop.Map{itemInterface: {
		"Category": fixed("ApplicationStatus"), "Id": fixed("zeitboard"), "Title": fixed("ZeitBoard"), "Status": fixed("Active"),
		"WindowId": fixed(int32(0)), "IconName": fixed(""), "IconPixmap": fixed(pictures),
		"OverlayIconName": fixed(""), "OverlayIconPixmap": fixed([]Pixels{}),
		"AttentionIconName": fixed(""), "AttentionIconPixmap": fixed([]Pixels{}), "AttentionMovieName": fixed(""),
		"ToolTip": fixed(toolTip{Pictures: []Pixels{}, Title: "ZeitBoard"}), "ItemIsMenu": fixed(false), "Menu": fixed(menuPath),
	}})
	if err != nil {
		return err
	}
	listed, err := prop.Export(bus, menuPath, prop.Map{menuInterface: {
		"Version": fixed(uint32(3)), "TextDirection": fixed("ltr"), "Status": fixed("normal"), "IconThemePath": fixed([]string{}),
	}})
	if err != nil {
		return err
	}
	for path, described := range map[dbus.ObjectPath]introspect.Interface{
		itemPath: {Name: itemInterface, Methods: introspect.Methods(item), Properties: properties.Introspection(itemInterface)},
		menuPath: {Name: menuInterface, Methods: introspect.Methods(panelMenu{c}), Properties: listed.Introspection(menuInterface)},
	} {
		node := &introspect.Node{Name: string(path), Interfaces: []introspect.Interface{introspect.IntrospectData, prop.IntrospectData, described}}
		if err := bus.Export(introspect.NewIntrospectable(node), path, "org.freedesktop.DBus.Introspectable"); err != nil {
			return err
		}
	}
	_, err = bus.RequestName(c.name, dbus.NameFlagDoNotQueue)
	return err
}

type toolTip struct {
	Icon     string
	Pictures []Pixels
	Title    string
	Text     string
}

// offer hands the item to whatever draws such icons, and tells ZeitBoard whether
// anything does.
func (c *panelController) offer() {
	c.mu.Lock()
	bus, name := c.bus, c.name
	c.mu.Unlock()
	if bus == nil {
		return
	}
	watcher := bus.Object(watcherName, watcherPath)
	shown := watcher.Call(watcherInterface+".RegisterStatusNotifierItem", dbus.FlagNoAutoStart, name).Err == nil
	if shown {
		host, err := watcher.GetProperty(watcherInterface + ".IsStatusNotifierHostRegistered")
		there, known := host.Value().(bool)
		shown = err == nil && (there || !known)
	}
	c.mu.Lock()
	changed := !c.told || c.shown != shown
	c.shown, c.told = shown, true
	tell := c.callbacks.AvailabilityChanged
	c.mu.Unlock()
	if changed && tell != nil {
		tell(shown)
	}
}

// watch follows a panel that comes, goes or is started again.
func (c *panelController) watch(signals <-chan *dbus.Signal) {
	for {
		select {
		case <-c.done:
			return
		case signal, open := <-signals:
			if !open {
				return
			}
			switch signal.Name {
			case busName + ".NameOwnerChanged", watcherInterface + ".StatusNotifierHostRegistered", watcherInterface + ".StatusNotifierHostUnregistered":
				c.offer()
			}
		}
	}
}

func (c *panelController) Notify(title, message string) error {
	c.mu.Lock()
	bus := c.bus
	c.mu.Unlock()
	if bus == nil {
		return ErrNotificationsUnavailable
	}
	hints := map[string]dbus.Variant{"desktop-entry": dbus.MakeVariant(menu.ApplicationID)}
	call := bus.Object(notices, noticesPath).Call(notices+".Notify", 0, "ZeitBoard", uint32(0), menu.ApplicationID, title, message, []string{}, hints, noticesExpireByItself)
	if call.Err != nil {
		return fmt.Errorf("%w: %w", ErrNotificationsUnavailable, call.Err)
	}
	return nil
}

func (c *panelController) Stop() error {
	c.mu.Lock()
	bus := c.bus
	c.bus = nil
	c.mu.Unlock()
	if bus == nil {
		return nil
	}
	close(c.done)
	return bus.Close()
}

func (c *panelController) call(choose func(Callbacks) func()) {
	c.mu.Lock()
	chosen := choose(c.callbacks)
	c.mu.Unlock()
	if chosen != nil {
		go chosen() // The panel waits for the answer, and quitting waits for the bus.
	}
}

// panelItem answers the panel about the icon.
type panelItem struct{ c *panelController }

func (i panelItem) Activate(_, _ int32) *dbus.Error {
	i.c.call(func(c Callbacks) func() { return c.Show })
	return nil
}
func (panelItem) SecondaryActivate(_, _ int32) *dbus.Error { return nil }
func (panelItem) ContextMenu(_, _ int32) *dbus.Error       { return nil }
func (panelItem) Scroll(_ int32, _ string) *dbus.Error     { return nil }
