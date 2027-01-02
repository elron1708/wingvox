//go:build !windows

package main

import "os"

func freierRAM() (float64, bool)         { return 0, false }
func freierPlatz(string) (float64, bool) { return 0, false }
func mitsterben(*os.Process)             {}
