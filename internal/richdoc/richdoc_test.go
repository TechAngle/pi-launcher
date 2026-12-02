package richdoc

import (
	"reflect"
	"testing"
)

func TestMarkdown(t *testing.T) {
	src := "# My Pack\n" +
		"<center><img src=\"https://cdn.example/banner.png\" alt=\"Banner\"></center>\n\n" +
		"A **cool** pack with [Sodium](https://modrinth.com/mod/sodium) and *more*.\n" +
		"Second line of the same paragraph.  \nHard break.\n\n" +
		"[![Discord](https://img.shields.io/discord/1.svg)](https://discord.gg/x)\n\n" +
		"## Features\n" +
		"- Fast\n" +
		"  - Very fast\n" +
		"* `snake_case_names` stay intact\n\n" +
		"> quoted text\n\n" +
		"---\n\n" +
		"```\ncode <b>here</b>\n```\n" +
		"| Mod | Version |\n|---|---|\n| JEI | 1.0 |\n\n" +
		"![shot][s1]\n\n[s1]: https://cdn.example/shot.jpg\n" +
		"Tom &amp; Jerry <3\n"
	got := FromMarkdown(src)
	want := []Block{
		{Kind: Heading, Level: 1, Text: "My Pack"},
		{Kind: Image, URL: "https://cdn.example/banner.png", Alt: "Banner"},
		{Kind: Para, Text: "A cool pack with Sodium and more. Second line of the same paragraph.\nHard break."},
		{Kind: Image, URL: "https://img.shields.io/discord/1.svg", Alt: "Discord"},
		{Kind: Heading, Level: 2, Text: "Features"},
		{Kind: Bullet, Level: 0, Text: "Fast"},
		{Kind: Bullet, Level: 1, Text: "Very fast"},
		{Kind: Bullet, Level: 0, Text: "snake_case_names stay intact"},
		{Kind: Quote, Text: "quoted text"},
		{Kind: Rule},
		{Kind: Code, Text: "code <b>here</b>"},
		{Kind: Para, Text: "Mod · Version"},
		{Kind: Para, Text: "JEI · 1.0"},
		{Kind: Image, URL: "https://cdn.example/shot.jpg", Alt: "shot"},
		{Kind: Para, Text: "Tom & Jerry <3"},
	}
	if !reflect.DeepEqual(got, want) {
		for i := range max(len(got), len(want)) {
			var g, w Block
			if i < len(got) {
				g = got[i]
			}
			if i < len(want) {
				w = want[i]
			}
			mark := "  "
			if g != w {
				mark = "!!"
			}
			t.Logf("%s %d got  %+v\n      want %+v", mark, i, g, w)
		}
		t.Fail()
	}
}

func TestHTML(t *testing.T) {
	src := `<p><span style="font-size:18px"><strong>Welcome</strong> to the&nbsp;pack!</span></p>
<p><img src="//media.forgecdn.net/attachments/1.png" alt="" width="600"></p>
<h2>Mods</h2><ul><li>Create</li><li><a href="x">JEI</a></li></ul>
<script>alert(1)</script><p>Line one<br>Line two</p><hr><hr>`
	got := FromHTML(src)
	want := []Block{
		{Kind: Para, Text: "Welcome to the pack!"},
		{Kind: Image, URL: "https://media.forgecdn.net/attachments/1.png"},
		{Kind: Heading, Level: 2, Text: "Mods"},
		{Kind: Bullet, Text: "Create"},
		{Kind: Bullet, Text: "JEI"},
		{Kind: Para, Text: "Line one\nLine two"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
