package db

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/asdine/storm/v3"
	"go.etcd.io/bbolt"
)

type User struct {
	ID   int    `storm:"id,increment"`
	Name string `storm:"index"`
}

const count = 10000

// --- Storm Benchmarks ---

func BenchmarkStormWrite(b *testing.B) {
	_ = os.Remove("storm.db")
	db, _ := storm.Open("storm.db")
	defer db.Close()

	start := time.Now()
	for i := 0; i < count; i++ {
		_ = db.Save(&User{Name: "User" + strconv.Itoa(i)})
	}
	fmt.Printf("Storm WRITE: %d users in %s\n", count, time.Since(start))
}

func BenchmarkStormRead(b *testing.B) {
	db, _ := storm.Open("storm.db")
	defer db.Close()

	var user User
	start := time.Now()
	for i := 1; i <= count; i++ {
		_ = db.One("ID", i, &user)
	}
	fmt.Printf("Storm READ: %d users in %s\n", count, time.Since(start))
}

func BenchmarkStormConcurrentWrite(b *testing.B) {
	_ = os.Remove("storm_concurrent.db")
	db, _ := storm.Open("storm_concurrent.db")
	defer db.Close()

	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = db.Save(&User{Name: "User" + strconv.Itoa(i)})
		}(i)
	}
	wg.Wait()
	fmt.Printf("Storm CONCURRENT WRITE: %d users in %s\n", count, time.Since(start))
}

func BenchmarkStormConcurrentRead(b *testing.B) {
	db, _ := storm.Open("storm.db")
	defer db.Close()

	start := time.Now()
	var wg sync.WaitGroup
	for i := 1; i <= count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var u User
			_ = db.One("ID", i, &u)
		}(i)
	}
	wg.Wait()
	fmt.Printf("Storm CONCURRENT READ: %d users in %s\n", count, time.Since(start))
}

// --- Bbolt Benchmarks ---

func BenchmarkBboltWrite(b *testing.B) {
	_ = os.Remove("bbolt.db")
	db, _ := bbolt.Open("bbolt.db", 0600, nil)
	defer db.Close()

	start := time.Now()
	_ = db.Update(func(tx *bbolt.Tx) error {
		bucket, _ := tx.CreateBucketIfNotExists([]byte("Users"))
		for i := 0; i < count; i++ {
			id := make([]byte, 8)
			binary.BigEndian.PutUint64(id, uint64(i))
			value := []byte("User" + strconv.Itoa(i))
			_ = bucket.Put(id, value)
		}
		return nil
	})
	fmt.Printf("Bbolt WRITE: %d users in %s\n", count, time.Since(start))
}

func BenchmarkBboltRead(b *testing.B) {
	db, _ := bbolt.Open("bbolt.db", 0600, nil)
	defer db.Close()

	start := time.Now()
	_ = db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte("Users"))
		for i := 0; i < count; i++ {
			id := make([]byte, 8)
			binary.BigEndian.PutUint64(id, uint64(i))
			_ = bucket.Get(id)
		}
		return nil
	})
	fmt.Printf("Bbolt READ: %d users in %s\n", count, time.Since(start))
}

func BenchmarkBboltConcurrentRead(b *testing.B) {
	db, _ := bbolt.Open("bbolt.db", 0600, nil)
	defer db.Close()

	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db.View(func(tx *bbolt.Tx) error {
				bucket := tx.Bucket([]byte("Users"))
				id := make([]byte, 8)
				binary.BigEndian.PutUint64(id, uint64(i))
				_ = bucket.Get(id)
				return nil
			})
		}(i)
	}
	wg.Wait()
	fmt.Printf("Bbolt CONCURRENT READ: %d users in %s\n", count, time.Since(start))
}
