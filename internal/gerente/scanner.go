package gerente

import (
	"bufio"
	"io"
)

// novoScanner lê linhas de log do docker com buffer grande: stack trace de
// Java estoura o limite padrão de 64 KiB do bufio.Scanner.
func novoScanner(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	return sc
}
