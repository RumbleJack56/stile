package manual

import "embed"

//go:embed overview.txt pages/*.txt
var files embed.FS

func Overview() string {
	text, err := files.ReadFile("overview.txt")
	if err != nil {
		panic(err)
	}
	return string(text)
}

func Page(name string) (string, bool) {
	text, err := files.ReadFile("pages/" + name + ".txt")
	if err != nil {
		return "", false
	}
	return string(text), true
}
