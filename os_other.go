//go:build !windows

package main

import "fmt"

func protect(s string) (string, error)   { return s, nil }
func unprotect(s string) (string, error) { return s, nil }
func alert(s string)                     { fmt.Println(s) }
func window(url, _ string)               { fmt.Println(url); select {} }
func openURL(string) error               { return nil }
func alreadyOpen() bool                  { return false }
func flashWindow()                       {}
func waitPid(int)                        {}
func titleBar(string)                    {}
func noteVersion()                       {}
