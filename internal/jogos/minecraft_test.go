package jogos

import "testing"

func TestParseLog(t *testing.T) {
	casos := []struct {
		linha   string
		jogador string
		entrou  bool
		ok      bool
	}{
		{"[23:14:52] [Server thread/INFO]: Steve joined the game", "Steve", true, true},
		{"[23:15:02] [Server thread/INFO]: Steve left the game", "Steve", false, true},
		{"[23:15:02] [Server thread/INFO]: Edu_2000 joined the game", "Edu_2000", true, true},
		// Chat não pode virar sessão: é o jogador falando, não entrando.
		{"[23:16:00] [Server thread/INFO]: <Steve> Alex joined the game", "", false, false},
		{"[23:16:00] [Server thread/INFO]: Done (41.2s)!", "", false, false},
		{"", "", false, false},
	}
	for _, c := range casos {
		j, entrou, ok := Minecraft{}.ParseLog(c.linha)
		if ok != c.ok || j != c.jogador || (ok && entrou != c.entrou) {
			t.Errorf("ParseLog(%q) = (%q, %v, %v); queria (%q, %v, %v)",
				c.linha, j, entrou, ok, c.jogador, c.entrou, c.ok)
		}
	}
}

func TestParseList(t *testing.T) {
	casos := []struct {
		saida string
		nomes []string
		max   int
		erro  bool
	}{
		{"There are 0 of a max of 20 players online:", nil, 20, false},
		{"There are 2 of a max of 20 players online: Steve, Alex", []string{"Steve", "Alex"}, 20, false},
		{"There are 1 of a max of 10 players online: Edu", []string{"Edu"}, 10, false},
		// Fork que escreve o uuid junto.
		{"There are 1 of a max of 8 players online: Steve (abc-123)", []string{"Steve"}, 8, false},
		{"resposta estranha", nil, 0, true},
	}
	for _, c := range casos {
		m := reList.FindStringSubmatch(c.saida)
		if c.erro {
			if m != nil {
				t.Errorf("esperava não reconhecer %q", c.saida)
			}
			continue
		}
		if m == nil {
			t.Errorf("não reconheceu %q", c.saida)
			continue
		}
		nomes := nomesDaLista(m[3])
		if len(nomes) != len(c.nomes) {
			t.Errorf("list(%q): %v, queria %v", c.saida, nomes, c.nomes)
			continue
		}
		for i := range nomes {
			if nomes[i] != c.nomes[i] {
				t.Errorf("list(%q): %v, queria %v", c.saida, nomes, c.nomes)
			}
		}
	}
}
