package cache_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gookit/cache"
	"github.com/gookit/goutil/dump"
	"github.com/gookit/goutil/strutil"
	"github.com/gookit/goutil/testutil/assert"
)

func TestNewMemoryCache(t *testing.T) {
	is := assert.New(t)
	c := cache.NewMemoryCache()

	key := "key"
	is.False(c.Has(key))

	err := c.Set(key, "value", cache.Seconds3)
	is.NoError(err)
	is.True(c.Has(key))

	val := c.Get(key)
	is.Equal("value", val)

	// del
	err = c.Del(key)
	is.NoError(err)
	is.False(c.Has(key))
}

type user struct {
	Age int
	Name string
}

func TestMemoryCache_object(t *testing.T) {
	is := assert.New(t)
	b1 := user {
		Age: 1,
		Name: "inhere",
	}

	c := cache.NewMemoryCache()

	key := strutil.RandomCharsV2(12)
	dump.P("cache key: " + key)

	is.False(c.Has(key))

	err := c.Set(key, b1, cache.Seconds3)
	is.NoError(err)
	is.True(c.Has(key))

	b2 := c.Get(key).(user)
	dump.P(b2)
	is.Equal("inhere", b2.Name)
}

func TestMemoryCache_expired(t *testing.T) {
	is := assert.New(t)
	c := cache.NewMemoryCache()

	key := "key"
	is.False(c.Has(key))

	err := c.Set(key, "value", cache.Seconds1)
	is.NoError(err)
	is.Equal("value", c.Get(key))

	time.Sleep(cache.Seconds2)

	is.Nil(c.Get(key))
}

func TestNewFileCache(t *testing.T) {
	is := assert.New(t)
	c := cache.NewFileCache("./testdata")

	key := "key"
	is.False(c.Has(key))

	// set
	err := c.Set(key, "cache value", cache.OneMinutes)
	is.NoError(err)
	is.True(c.Has(key))

	err = c.Set("key2", "cache value2", cache.TwoMinutes)
	is.NoError(err)

	// get
	val := c.Get(key)
	is.Equal("cache value", val)

	// del
	err = c.Del(key)
	is.NoError(err)
	is.False(c.Has(key))
}

func TestFileCache_object(t *testing.T) {
	is := assert.New(t)
	c := cache.NewFileCache("./testdata")
	c.WithOptions(cache.WithEncode(true))

	b1 := user {
		Age: 12,
		Name: "inhere",
	}

	key := strutil.RandomCharsV2(12)
	dump.P("cache key: " + c.Key(key))

	err := c.Set(key, b1, cache.Seconds3)
	is.NoError(err)
	is.True(c.Has(key))

	val := c.Get(key)
	dump.P("cache get:", val)

	// val2 := c.GetAs()
	// dump.P("cache get:", val)
}

func TestDefManager(t *testing.T) {
	is := assert.New(t)
	num := cache.UnregisterAll()
	is.Equal(0, num)
	is.Equal(0, cache.Unregister("not_exist"))

	cache.Register(cache.DvrMemory, cache.NewMemoryCache())
	is.Equal(cache.DvrMemory, cache.Std().DefName())

	key := "name"

	// set
	err := cache.Set(key, "cache value", cache.TwoMinutes)
	is.NoError(err)
	is.True(cache.Has(key))

	// get
	val := cache.Get(key)
	is.Equal("cache value", val)

	// del
	is.NoError(cache.Del(key))
	is.False(cache.Has(key))

	is.NoError(cache.Clear())

	num = cache.UnregisterAll()
	is.Gte(num, 1)
}

// run with -race, or watch for "fatal error: concurrent map writes"
func TestMemoryCache_concurrentGetExpired(t *testing.T) {
	c := cache.NewMemoryCache()
	const n = 1000
	for i := 0; i < n; i++ {
		assert.NoErr(t, c.Set(strconv.Itoa(i), i, time.Nanosecond))
	}
	time.Sleep(2100 * time.Millisecond) // the expiry time has a resolution of one second

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < n; i++ {
				_ = c.Get(strconv.Itoa(i))
				_ = c.Has(strconv.Itoa(i))
			}
			_ = c.GetMulti([]string{"1", "2"})
		}()
	}
	wg.Wait()
	assert.Eq(t, 0, c.Count())
}

func TestFileCache_getMultiFromFile(t *testing.T) {
	dir := t.TempDir()
	assert.NoErr(t, cache.NewFileCache(dir).Set("k1", "v1", cache.Seconds3))

	// a new instance has nothing in memory, it reads the file
	done := make(chan map[string]any, 1)
	go func() { done <- cache.NewFileCache(dir).GetMulti([]string{"k1", "k2"}) }()

	select {
	case data := <-done:
		assert.Eq(t, "v1", data["k1"])
		assert.Nil(t, data["k2"])
	case <-time.After(5 * time.Second):
		t.Fatal("GetMulti() does not return")
	}
}
