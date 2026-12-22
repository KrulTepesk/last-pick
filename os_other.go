//go:build !windows

package main

import "fmt"

func protect(s string) (string, error)   { return s, nil }
func unprotect(s string) (string, error) { return s, nil }
func alert(s string)                     { fmt.Println(s) }
func window(url, _ string, _ *App)       { fmt.Println(url); select {} }
func openURL(string) error               { return nil }
func alreadyOpen() bool                  { return false }
func flashWindow()                       {}
func waitPid(int)                        {}
func titleBar(string)                    {}
func noteVersion()                       {}
func watching() bool                     { return false }
func balloon(a, b, c string)             { fmt.Println("aviso:", a, "|", b, "|", c) }
func autoStart() bool                    { return false }
func setAutoStart(bool) error            { return nil }
func removeTray()                        {}
