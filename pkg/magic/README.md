# magic

Pacote Go que identifica o tipo de um arquivo pelos seus *magic bytes*, sem depender da extensão do nome. Usa apenas a biblioteca padrão.

## Requisitos

Go 1.22 ou superior.

## Uso

Substitua `seu/modulo/magic` pelo caminho de importação do seu projeto.

```go
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"seu/modulo/magic"
)

// Bytes necessários para cobrir a assinatura mais distante (ISO 9660).
const headerSize = 0x8001 + 5

func main() {
	f, err := os.Open("arquivo")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	header := make([]byte, headerSize)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		log.Fatal(err)
	}

	ft, err := magic.Lookup(header[:n])
	if errors.Is(err, magic.ErrUnknown) {
		fmt.Println("tipo desconhecido")
		return
	}
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(ft.Extension, ft.MIME, ft.Description)
}
```

## Tipos personalizados

```go
detector := magic.NewDetector(slices.Concat(magic.Types, []magic.FileType{
	{Magic: []byte("MYFMT"), Extension: "my", Description: "Meu formato"},
}))

ft, err := detector.Detect(data)
```

Alterar `magic.Types` em tempo de execução não afeta `Lookup`.

## Prioridade de detecção

1. Assinatura com mais bytes verificados (assinaturas só com zeros contam como zero).
2. Em caso de empate, maior offset.
3. Persistindo o empate, ordem de declaração.

## API

| Símbolo | Descrição |
|---|---|
| `Lookup(data)` | Detecta usando os tipos embutidos |
| `NewDetector(types)` | Cria um detector com um conjunto próprio |
| `Detector.Detect(data)` | Detecta usando esse conjunto |
| `ErrUnknown` | Nenhuma assinatura corresponde |
| `LookupSync`, `LookupWithConfig`, `LookupConfig` | Obsoletos, mantidos por compatibilidade |

## Estrutura

| Arquivo | Conteúdo |
|---|---|
| `filetype.go` | `FileType` e comparação de assinaturas |
| `detector.go` | Ordenação e detecção |
| `lookup.go` | API pública |
| `types.go` | Composição de `Types` |
| `types_*.go` | Assinaturas por categoria |
| `lookup_test.go` | Testes |

Para incluir um formato embutido, adicione uma entrada no `types_*.go` correspondente e um caso em `lookup_test.go`.

## Testes

```sh
go test ./...
```

## Limitações

- A detecção olha apenas assinaturas e não valida o conteúdo do arquivo.
- `Extension` e `MIME` podem vir vazios.
- `ts` (`G`) e `json` (`{`) usam um único byte e geram falsos positivos.
- DOCX, JAR e ODF são identificados como `zip`.
- JPEG Exif (`FF D8 FF E1`) não é reconhecido.
- A assinatura MOBI atual precisa ser revisada.
- WebM só é reconhecido com a marca no offset 31; os demais aparecem como `mkv`.

## Referências

- [List of file signatures](https://en.wikipedia.org/wiki/List_of_file_signatures)
- [Tipos MIME (MDN)](https://developer.mozilla.org/pt-BR/docs/Web/HTTP/MIME_types)