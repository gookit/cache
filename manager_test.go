package cache_test

import (
	"errors"
	"testing"

	"github.com/gookit/cache"
)

type failingDriver struct {
	cache.Cache
	err error
}

func (d failingDriver) Close() error { return d.err }
func (d failingDriver) Clear() error { return d.err }

func TestManagerDriverErrors(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")

	for name, run := range map[string]func(*cache.Manager) error{
		"Close":    (*cache.Manager).Close,
		"ClearAll": (*cache.Manager).ClearAll,
	} {
		t.Run(name, func(t *testing.T) {
			m := cache.NewManager()
			m.Register("ok", cache.NewMemoryCache())
			if err := run(m); err != nil {
				t.Fatal(err)
			}

			m.Register("first", failingDriver{err: first})
			if err := run(m); err != first {
				t.Errorf("expected original error, got %v", err)
			}

			m.Register("second", failingDriver{err: second})
			err := run(m)
			if !errors.Is(err, first) || !errors.Is(err, second) {
				t.Errorf("expected both driver errors, got %v", err)
			}
		})
	}
}
