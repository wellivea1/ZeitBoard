package tray

import "github.com/godbus/dbus/v5"

// The icon's menu, as com.canonical.dbusmenu: the panel asks what is in it and
// says what was chosen.
const (
	menuPath      = dbus.ObjectPath("/MenuBar")
	menuInterface = "com.canonical.dbusmenu"

	menuRoot, menuShow, menuQuit = int32(0), int32(1), int32(2)
)

type (
	menuLayout struct {
		ID         int32
		Properties map[string]dbus.Variant
		Children   []dbus.Variant
	}
	menuItem struct {
		ID         int32
		Properties map[string]dbus.Variant
	}
	menuEvent struct {
		ID        int32
		Event     string
		Data      dbus.Variant
		Timestamp uint32
	}
	panelMenu struct{ c *panelController }
)

func menuProperties(id int32) map[string]dbus.Variant {
	switch id {
	case menuRoot:
		return map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")}
	case menuShow:
		return map[string]dbus.Variant{"label": dbus.MakeVariant("Open ZeitBoard"), "enabled": dbus.MakeVariant(true), "visible": dbus.MakeVariant(true)}
	case menuQuit:
		return map[string]dbus.Variant{"label": dbus.MakeVariant("Quit"), "enabled": dbus.MakeVariant(true), "visible": dbus.MakeVariant(true)}
	}
	return map[string]dbus.Variant{}
}

func layoutOf(id, depth int32) menuLayout {
	layout := menuLayout{ID: id, Properties: menuProperties(id), Children: []dbus.Variant{}}
	if id == menuRoot && depth != 0 {
		for _, child := range []int32{menuShow, menuQuit} {
			layout.Children = append(layout.Children, dbus.MakeVariant(layoutOf(child, 0)))
		}
	}
	return layout
}

func (panelMenu) GetLayout(parent, depth int32, _ []string) (uint32, menuLayout, *dbus.Error) {
	return 1, layoutOf(parent, depth), nil
}

func (panelMenu) GetGroupProperties(ids []int32, _ []string) ([]menuItem, *dbus.Error) {
	if len(ids) == 0 {
		ids = []int32{menuRoot, menuShow, menuQuit}
	}
	items := make([]menuItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, menuItem{ID: id, Properties: menuProperties(id)})
	}
	return items, nil
}

func (panelMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	if value, found := menuProperties(id)[name]; found {
		return value, nil
	}
	return dbus.MakeVariant(""), nil
}

func (m panelMenu) Event(id int32, event string, _ dbus.Variant, _ uint32) *dbus.Error {
	if event == "clicked" {
		m.c.call(func(c Callbacks) func() {
			switch id {
			case menuShow:
				return c.Show
			case menuQuit:
				return c.Quit
			}
			return nil
		})
	}
	return nil
}

func (m panelMenu) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	for _, one := range events {
		_ = m.Event(one.ID, one.Event, one.Data, one.Timestamp)
	}
	return []int32{}, nil
}

func (panelMenu) AboutToShow(int32) (bool, *dbus.Error) { return false, nil }

func (panelMenu) AboutToShowGroup([]int32) (updates, wrong []int32, _ *dbus.Error) {
	return []int32{}, []int32{}, nil
}
