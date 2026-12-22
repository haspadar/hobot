package hobot

import (
	"errors"
	"sync"
)

var errNoFreeProxy = errors.New("no free compatible proxy")

// Each service owns one rotation. Explicit selections may share a route, so
// count them too before making that endpoint available for automatic use.
type proxyRotation struct {
	mu     sync.Mutex
	order  []string
	next   int
	byName map[string]*proxySlot
}

type proxySlot struct {
	active            int
	browserCompatible bool
}

func newProxyRotation(routes proxyRoutes) *proxyRotation {
	if len(routes.endpoints) == 0 {
		return nil
	}
	rotation := &proxyRotation{order: distinctProxyNames(routes), byName: make(map[string]*proxySlot)}
	slots := make(map[string]*proxySlot)
	for name, endpoint := range routes.endpoints {
		key := endpoint.String()
		if slots[key] == nil {
			slots[key] = &proxySlot{browserCompatible: endpoint.User == nil}
		}
		rotation.byName[name] = slots[key]
	}
	return rotation
}

func (r *proxyRotation) reserve(o *Operation) (func(), error) {
	if r == nil || o.directRoute {
		return nil, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if o.Proxy == "" {
		for offset := range len(r.order) {
			i := (r.next + offset) % len(r.order)
			name := r.order[i]
			slot := r.byName[name]
			if slot.active != 0 || (o.Mode == "browser" && !slot.browserCompatible) {
				continue
			}
			o.Proxy = name
			r.next = (i + 1) % len(r.order)
			break
		}
		if o.Proxy == "" {
			return nil, errNoFreeProxy
		}
	}
	slot := r.byName[o.Proxy]
	if slot == nil {
		return nil, errors.New("unknown proxy or pool")
	}
	slot.active++
	return func() {
		r.mu.Lock()
		slot.active--
		r.mu.Unlock()
	}, nil
}
