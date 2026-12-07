// Munger es el transformador principal de html2graph: lee un documento HTML
// o JSON bien formado y escribe su árbol completo como un grafo en el formato
// pedido.
//
// Toda la línea de órdenes está en internal/cli; este programa solo le da su
// nombre y sus reglas. Las reglas (el tipo Rules, en rules_gen.go) no se
// escriben a mano: las genera cmd/gen desde config/todos.json, que incluye
// todas las categorías de elementos, de modo que el grafo es el árbol
// completo, igual que con rules.Default.
//
// Uso:
//
//	munger [-in tipo] [-out formato] [-o salida] [-all dir] fichero
//
// Códigos de salida: 0 correcto, 1 error en la entrada, 2 error de uso.
package main

import (
	"os"

	"github.com/javieralvarezlo/html2graph/internal/cli"
)

// rules_gen.go se regenera con go generate ./cmd/munger (o make generate).
// Con -reglas, cmd/gen escribe solo las reglas y no toca este fichero; -o .
// es este mismo directorio, porque go generate ejecuta la orden en él.
//
//go:generate go run ../gen -config ../../config/todos.json -o . -reglas

// main ejecuta la línea de órdenes común con el nombre munger y las reglas
// generadas, y termina con su código de salida.
func main() {
	os.Exit(cli.Run("munger", Rules{}, os.Args[1:], os.Stdout, os.Stderr))
}
