package main

import (
	"fmt"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

func watchParts() {
	sample.Parts = func(name string, took time.Duration) {
		if took > 300*time.Millisecond {
			fmt.Printf("%s %s took %.1f s\n", time.Now().Format("04:05"), name, took.Seconds())
		}
	}
}
