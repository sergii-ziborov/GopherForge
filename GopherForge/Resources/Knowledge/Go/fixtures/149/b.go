package main

import "fmt"

var x = trace("b var")

func init() { fmt.Println("b init") }
