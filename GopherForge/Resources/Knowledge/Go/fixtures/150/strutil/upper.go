package textutil // the package clause, not the directory, names the package

import "strings"

func Shout(s string) string { return strings.ToUpper(s) + "!" }
