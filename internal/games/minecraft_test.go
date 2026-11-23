package games

import "testing"

func TestParseLog(t *testing.T) {
	cases := []struct {
		line   string
		player string
		joined bool
		ok     bool
	}{
		{"[23:14:52] [Server thread/INFO]: Steve joined the game", "Steve", true, true},
		{"[23:15:02] [Server thread/INFO]: Steve left the game", "Steve", false, true},
		{"[23:15:02] [Server thread/INFO]: Edu_2000 joined the game", "Edu_2000", true, true},
		{"[23:16:00] [Server thread/INFO]: <Steve> Alex joined the game", "", false, false},
		{"[23:16:00] [Server thread/INFO]: Done (41.2s)!", "", false, false},
		{"", "", false, false},
	}
	for _, c := range cases {
		j, joined, ok := Minecraft{}.ParseLog(c.line)
		if ok != c.ok || j != c.player || (ok && joined != c.joined) {
			t.Errorf("ParseLog(%q) = (%q, %v, %v); queria (%q, %v, %v)",
				c.line, j, joined, ok, c.player, c.joined, c.ok)
		}
	}
}

func TestParsePlayerList(t *testing.T) {
	cases := []struct {
		output  string
		names   []string
		max     int
		wantErr bool
	}{
		{"There are 0 of a max of 20 players online:", nil, 20, false},
		{"There are 2 of a max of 20 players online: Steve, Alex", []string{"Steve", "Alex"}, 20, false},
		{"There are 1 of a max of 10 players online: Edu", []string{"Edu"}, 10, false},
		{"There are 1 of a max of 8 players online: Steve (abc-123)", []string{"Steve"}, 8, false},
		{"resposta estranha", nil, 0, true},
	}
	for _, c := range cases {
		m := reList.FindStringSubmatch(c.output)
		if c.wantErr {
			if m != nil {
				t.Errorf("esperava não reconhecer %q", c.output)
			}
			continue
		}
		if m == nil {
			t.Errorf("não reconheceu %q", c.output)
			continue
		}
		names := namesFromList(m[3])
		if len(names) != len(c.names) {
			t.Errorf("list(%q): %v, queria %v", c.output, names, c.names)
			continue
		}
		for i := range names {
			if names[i] != c.names[i] {
				t.Errorf("list(%q): %v, queria %v", c.output, names, c.names)
			}
		}
	}
}
