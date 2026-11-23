#!/usr/bin/env python3
"""Cliente mínimo do protocolo do Minecraft, para testar o gateway do painel.

Não existe cliente de Minecraft no dragon, então é com isto que se prova o
wake-on-connect.

    ./mcping.py status localhost 25565           # Server List Ping: lê o MOTD
    ./mcping.py login  localhost 25565 Edu       # tenta entrar (acorda o servidor)
    ./mcping.py login  localhost 25565 Edu 769   # com um número de protocolo

O número de protocolo importa no login: se não casar com a versão do
servidor, o próprio Minecraft recusa com "incompatible". 767 = 1.21.1,
769 = 1.21.4. Lista: https://minecraft.wiki/w/Protocol_version
"""

import json
import socket
import struct
import sys
import time

PROTOCOLO = 767  # 1.21.1; dá para trocar pelo último argumento


def varint(valor: int) -> bytes:
    saida = b""
    while True:
        b = valor & 0x7F
        valor >>= 7
        if valor:
            saida += bytes([b | 0x80])
        else:
            saida += bytes([b])
            return saida


def ler_varint(sock: socket.socket) -> int:
    valor = 0
    for i in range(5):
        (b,) = struct.unpack("B", ler_exato(sock, 1))
        valor |= (b & 0x7F) << (7 * i)
        if not b & 0x80:
            return valor
    raise ValueError("varint longo demais")


def ler_exato(sock: socket.socket, n: int) -> bytes:
    dados = b""
    while len(dados) < n:
        pedaco = sock.recv(n - len(dados))
        if not pedaco:
            raise EOFError("conexão fechada pelo servidor")
        dados += pedaco
    return dados


def cadeia(s: str) -> bytes:
    b = s.encode("utf-8")
    return varint(len(b)) + b


def pacote(ident: int, *partes: bytes) -> bytes:
    corpo = varint(ident) + b"".join(partes)
    return varint(len(corpo)) + corpo


def handshake(host: str, porta: int, estado: int) -> bytes:
    return pacote(
        0x00,
        varint(PROTOCOLO),
        cadeia(host),
        struct.pack(">H", porta),
        varint(estado),
    )


def ler_pacote(sock: socket.socket) -> tuple[int, bytes]:
    tam = ler_varint(sock)
    corpo = ler_exato(sock, tam)
    # o id é um varint no começo do corpo
    ident, desloc = 0, 0
    for i in range(5):
        b = corpo[i]
        ident |= (b & 0x7F) << (7 * i)
        desloc = i + 1
        if not b & 0x80:
            break
    return ident, corpo[desloc:]


def ler_cadeia(dados: bytes) -> str:
    tam, desloc = 0, 0
    for i in range(5):
        b = dados[i]
        tam |= (b & 0x7F) << (7 * i)
        desloc = i + 1
        if not b & 0x80:
            break
    return dados[desloc : desloc + tam].decode("utf-8", "replace")


def status(host: str, porta: int) -> None:
    inicio = time.time()
    with socket.create_connection((host, porta), timeout=15) as s:
        s.sendall(handshake(host, porta, 1))
        s.sendall(pacote(0x00))
        ident, dados = ler_pacote(s)
        if ident != 0x00:
            print(f"resposta inesperada: id=0x{ident:02x}")
            sys.exit(1)
        info = json.loads(ler_cadeia(dados))

        # ping/pong, para medir latência como o jogo faz
        carga = 0x1234
        s.sendall(pacote(0x01, struct.pack(">q", carga)))
        pident, pdados = ler_pacote(s)
        pong = struct.unpack(">q", pdados[:8])[0] if pident == 0x01 else None

    ms = (time.time() - inicio) * 1000
    desc = info.get("description")
    if isinstance(desc, dict):
        desc = desc.get("text", "")
    print(f"versão   : {info.get('version', {}).get('name')}")
    print(f"protocolo: {info.get('version', {}).get('protocol')}")
    jog = info.get("players", {})
    print(f"jogadores: {jog.get('online')}/{jog.get('max')}")
    amostra = jog.get("sample") or []
    if amostra:
        print(f"           {', '.join(p.get('name', '?') for p in amostra)}")
    print(f"MOTD     : {desc}")
    print(f"pong     : {'ok (0x%x)' % pong if pong == carga else pong}")
    print(f"tempo    : {ms:.0f} ms")


def login(host: str, porta: int, nome: str) -> None:
    inicio = time.time()
    with socket.create_connection((host, porta), timeout=60) as s:
        s.sendall(handshake(host, porta, 2))
        # Login Start: nome + UUID (1.20.2+). O gateway só lê o nome.
        s.sendall(pacote(0x00, cadeia(nome), b"\x00" * 16))
        try:
            ident, dados = ler_pacote(s)
        except EOFError:
            print("servidor fechou a conexão sem responder")
            sys.exit(1)
        decorrido = time.time() - inicio
        if ident == 0x00:
            msg = ler_cadeia(dados)
            try:
                msg = json.loads(msg).get("text", msg)
            except Exception:
                pass
            print(f"recusado depois de {decorrido:.1f}s:")
            print(f"  {msg}")
        elif ident == 0x01:
            print(f"chegou Encryption Request depois de {decorrido:.1f}s")
            print("  => o gateway costurou a conexão com o servidor de verdade")
        elif ident == 0x02:
            print(f"Login Success depois de {decorrido:.1f}s (servidor em offline mode)")
        elif ident == 0x03:
            print(f"Set Compression depois de {decorrido:.1f}s")
            print("  => o gateway costurou a conexão com o servidor de verdade")
        else:
            print(f"pacote id=0x{ident:02x} depois de {decorrido:.1f}s")


def main() -> None:
    if len(sys.argv) < 4:
        print(__doc__)
        sys.exit(2)
    global PROTOCOLO
    modo, host, porta = sys.argv[1], sys.argv[2], int(sys.argv[3])
    if len(sys.argv) > 5:
        PROTOCOLO = int(sys.argv[5])
    if modo == "status":
        status(host, porta)
    elif modo == "login":
        login(host, porta, sys.argv[4] if len(sys.argv) > 4 else "Testador")
    else:
        print(__doc__)
        sys.exit(2)


if __name__ == "__main__":
    main()
