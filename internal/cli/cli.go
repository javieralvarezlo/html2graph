// Package cli es la línea de órdenes de html2graph, compartida por el
// transformador principal (munger) y por los que genera cmd/gen: lee un
// documento HTML o JSON bien formado y escribe su árbol como un grafo en el
// formato pedido.
//
// Une los bloques del code munger activo de Herrington en un pipeline
// (fichero → tokenizer → parser → transformación → aplanado → plantilla →
// fichero) y no contiene lógica propia más allá de leer las opciones, elegir
// los bloques y comunicar los errores. Las reglas de la transformación no
// son suyas: las recibe Run, de modo que cada transformador es un main
// mínimo que llama a Run con sus reglas y su nombre.
//
// Uso:
//
//	<nombre> [-in tipo] [-out formato] [-o salida] [-all dir] fichero
//
// Códigos de salida: 0 correcto, 1 error en la entrada, 2 error de uso.
package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/javieralvarezlo/html2graph/internal/htmltok"
	"github.com/javieralvarezlo/html2graph/internal/jsontok"
	"github.com/javieralvarezlo/html2graph/internal/model"
	"github.com/javieralvarezlo/html2graph/internal/parser"
	"github.com/javieralvarezlo/html2graph/internal/rules"
	"github.com/javieralvarezlo/html2graph/internal/token"
	"github.com/javieralvarezlo/html2graph/internal/transform"
	"github.com/javieralvarezlo/html2graph/internal/writer"
)

// Códigos de salida.
const (
	ExitOK    = 0
	ExitInput = 1 // error en la entrada (o al escribir la salida)
	ExitUsage = 2 // error en la línea de órdenes
)

// helpHint es la línea que sigue a todo mensaje de error de uso; el %s es
// el nombre del transformador.
const helpHint = "Ejecute «%s -h» para ver la ayuda."

// help es el texto de la ayuda (-h). %[1]s es el nombre del transformador,
// %[2]s la lista de tipos de entrada y %[3]s la de formatos de salida.
const help = `Uso: %[1]s [-in tipo] [-out formato] [-o salida] [-all dir] fichero

Lee un documento HTML o JSON bien formado y escribe su árbol como un grafo.
Las opciones van antes del fichero.

Opciones:
  -in tipo      tipo de entrada: %[2]s. Si no se indica, se deduce de la
                extensión del fichero (.html o .htm para HTML, .json para
                JSON); si se indica, manda sobre la extensión
  -out formato  formato de salida (por defecto, dot):
                %[3]s
  -o salida     fichero de salida (por defecto, la salida estándar)
  -all dir      escribe todos los formatos en el directorio dir, que se crea
                si no existe: un fichero por formato con el nombre del de
                entrada y la extensión del formato (GraphSON, .json); no se
                combina con -out ni con -o
  -h            muestra esta ayuda

Ejemplos:
  %[1]s ejemplos/ok/enunciado.html
  %[1]s -o enunciado.dot ejemplos/ok/enunciado.html
  %[1]s -out gexf -o rico.gexf ejemplos/ok/rico.html
  %[1]s -out graphml -o anidado.graphml ejemplos/ok/anidado.json
  %[1]s -in html -out gml -o pagina.gml pagina.txt
  %[1]s -all salidas ejemplos/ok/anidado.json

Códigos de salida: 0 correcto, 1 error en la entrada, 2 error de uso.
`

// parseFunc analiza el texto de un documento y devuelve su árbol: reúne el
// tokenizer y el parser de un tipo de entrada.
type parseFunc func(src string) (*model.Node, error)

// parsers es el registro de tipos de entrada, por nombre. Añadir un tipo
// exige su tokenizer, su parser y una línea aquí (y en inputTypes, si tiene
// una extensión propia).
var parsers = map[string]parseFunc{
	"html": func(src string) (*model.Node, error) { return parser.ParseHTML(htmltok.New(src)) },
	"json": func(src string) (*model.Node, error) { return parser.ParseJSON(jsontok.New(src)) },
}

// inputTypes asocia cada extensión de fichero con su tipo de entrada.
var inputTypes = map[string]string{
	".html": "html",
	".htm":  "html",
	".json": "json",
}

// target es un destino de la salida: un fichero y el formato que se escribe
// en él.
type target struct {
	path   string        // fichero de salida; vacío para la salida estándar
	writer writer.Writer // escritor del formato
}

// options son las opciones de una ejecución, ya comprobadas.
type options struct {
	input   string    // fichero de entrada
	parse   parseFunc // tokenizer y parser del tipo de entrada
	allDir  string    // directorio de -all; vacío si no se ha usado
	targets []target  // una salida por formato: una sola salvo con -all
}

// Run ejecuta el transformador name con las reglas r y los argumentos args
// (sin el nombre del programa), escribe el grafo en stdout o en los ficheros
// de salida y los mensajes de error, precedidos de «name: », en stderr, y
// devuelve el código de salida.
func Run(name string, r rules.Rules, args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(stdout, help, name, strings.Join(inputTypeNames(), ", "), strings.Join(writer.Formats(), ", "))
		return ExitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		fmt.Fprintf(stderr, helpHint+"\n", name)
		return ExitUsage
	}

	// Primero se generan todas las salidas y solo después se escribe la
	// primera: una entrada errónea no crea ningún fichero ni el directorio.
	outs, err := convert(opts, r)
	if err == nil {
		err = writeOutputs(opts, outs, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return ExitInput
	}

	return ExitOK
}

// parseArgs lee las opciones y el fichero de args y comprueba que la orden
// es correcta. Devuelve flag.ErrHelp si se ha pedido la ayuda, o un error de
// uso con el mensaje para el usuario.
func parseArgs(args []string) (options, error) {
	// El paquete flag no escribe nada (su salida se descarta): la ayuda y
	// los mensajes de error los escribe Run, en español. El nombre del
	// conjunto no aparece en ningún mensaje.
	flags := flag.NewFlagSet("munger", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	in := flags.String("in", "", "tipo de entrada")
	format := flags.String("out", "dot", "formato de salida")
	output := flags.String("o", "", "fichero de salida")
	allDir := flags.String("all", "", "directorio para todos los formatos")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return options{}, err
	}
	if err != nil {
		return options{}, fmt.Errorf("opción incorrecta: %v", err)
	}

	// Las opciones que aparecen en la orden, aunque tengan el valor por
	// defecto: -all no se combina con -out ni con -o, ni siquiera con
	// «-out dot».
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["all"] {
		switch {
		case *allDir == "":
			return options{}, errors.New("la opción -all necesita un directorio")
		case set["o"]:
			return options{}, errors.New("las opciones -all y -o no pueden usarse juntas: -all escribe cada formato en su propio fichero")
		case set["out"]:
			return options{}, errors.New("las opciones -all y -out no pueden usarse juntas: -all escribe todos los formatos")
		}
	}

	// Tiene que quedar exactamente un argumento: el fichero de entrada.
	switch flags.NArg() {
	case 0:
		return options{}, errors.New("falta el fichero de entrada")
	case 1:
	default:
		return options{}, fmt.Errorf("sobran argumentos: %s", strings.Join(flags.Args()[1:], " "))
	}
	input := flags.Arg(0)

	inputType := *in
	if !set["in"] {
		inputType, err = inputTypeOf(input)
		if err != nil {
			return options{}, err
		}
	}
	parse, ok := parsers[inputType]
	if !ok {
		return options{}, fmt.Errorf("tipo de entrada «%s» inexistente; tipos disponibles: %s",
			inputType, strings.Join(inputTypeNames(), ", "))
	}

	// Los formatos y los ficheros de salida se comprueban antes de leer
	// nada: un formato inexistente es un error de uso aunque el fichero
	// también tenga errores.
	targets, err := outputTargets(input, *format, *output, *allDir)
	if err != nil {
		return options{}, err
	}

	return options{input: input, parse: parse, allDir: *allDir, targets: targets}, nil
}

// inputTypeOf deduce el tipo de entrada de la extensión del fichero, sin
// distinguir mayúsculas.
func inputTypeOf(input string) (string, error) {
	inputType, ok := inputTypes[strings.ToLower(filepath.Ext(input))]
	if !ok {
		return "", fmt.Errorf("no se puede deducir el tipo de entrada de «%s»: la extensión debe ser .html, .htm o .json; "+
			"si no, indique el tipo con -in html o -in json", input)
	}

	return inputType, nil
}

// inputTypeNames devuelve los nombres de los tipos de entrada, en orden
// alfabético.
func inputTypeNames() []string {
	return slices.Sorted(maps.Keys(parsers))
}

// outputTargets devuelve los destinos de la salida: el formato format en el
// fichero output (vacío para la salida estándar) o, si allDir no está
// vacío, todos los formatos en allDir, cada uno en un fichero con el nombre
// de input y la extensión del formato. Es un error de uso un formato
// inexistente o una salida que sobrescribiría el fichero de entrada.
func outputTargets(input, format, output, allDir string) ([]target, error) {
	formats := []string{format}
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	if allDir != "" {
		formats = writer.Formats()
	}

	var targets []target
	for _, name := range formats {
		w, err := writer.Lookup(name)
		if err != nil {
			return nil, err
		}
		path := output
		if allDir != "" {
			path = filepath.Join(allDir, base+w.Ext)
		}
		// Con una entrada .json, la salida GraphSON de -all se llama igual
		// que la entrada; si el directorio es el de la entrada, la
		// sustituiría por el grafo.
		if path != "" && sameFile(path, input) {
			return nil, fmt.Errorf("la salida «%s» sobrescribiría el fichero de entrada; elija otro fichero o directorio de salida", path)
		}
		targets = append(targets, target{path: path, writer: w})
	}

	return targets, nil
}

// sameFile dice si las rutas a y b nombran el mismo fichero: si coinciden
// una vez completas y limpias, o si existen las dos y el sistema operativo
// dice que son el mismo (enlaces, o mayúsculas distintas en los sistemas de
// ficheros que no las distinguen, como los de Windows y macOS).
func sameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil && errB == nil && absA == absB {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// convert lee el fichero de entrada y devuelve el grafo ya escrito en el
// formato de cada destino, en el mismo orden, transformando el árbol con
// las reglas r. Es el pipeline del code munger: tokenizer → parser →
// transformación → aplanado → plantilla. La entrada se analiza una sola vez
// aunque haya varios destinos, y todas las salidas se generan completas en
// memoria para no dejar ficheros a medias si algo falla.
//
// Los errores llevan delante el fichero de entrada: los que tienen posición
// quedan como «fichero:línea:columna: mensaje» y el resto como «fichero:
// mensaje».
func convert(opts options, r rules.Rules) ([][]byte, error) {
	src, err := readInput(opts.input)
	if err != nil {
		return nil, err
	}

	root, err := opts.parse(src)
	if err != nil {
		// Los errores léxicos y sintácticos llevan línea y columna; con el
		// nombre del fichero delante quedan como fichero:línea:columna.
		var posErr *token.PosError
		if errors.As(err, &posErr) {
			return nil, fmt.Errorf("%s:%w", opts.input, err)
		}
		return nil, fmt.Errorf("%s: %w", opts.input, err)
	}

	// Transformación del árbol según las reglas del transformador. Un
	// Flatten sobre la raíz puede dejar varias raíces: es un error de la
	// entrada combinada con las reglas.
	root, err = transform.Apply(root, r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", opts.input, err)
	}

	g := model.Flatten(root)
	outs := make([][]byte, len(opts.targets))
	for i, t := range opts.targets {
		var out bytes.Buffer
		if err := t.writer.Write(&out, g); err != nil {
			return nil, err
		}
		outs[i] = out.Bytes()
	}

	return outs, nil
}

// readInput devuelve el contenido del fichero path, o un error que nombra el
// fichero y da la causa.
func readInput(path string) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("no se puede leer «%s»: %v", path, cause(err))
	}

	return string(src), nil
}

// writeOutputs escribe cada salida outs[i] en el destino opts.targets[i].
// Con -all crea antes el directorio, si no existe.
//
// Los ficheros se escriben en dos pasos para no dejar nunca uno a medias ni
// una parte de los de -all: primero cada salida en un fichero temporal del
// mismo directorio que su destino y, solo si se han escrito todas, se
// renombran a sus nombres definitivos (un renombrado dentro de un
// directorio sustituye el fichero de una vez). Si algo falla antes, se
// borran los temporales, y el directorio de -all si lo había creado esta
// ejecución y ha quedado vacío.
func writeOutputs(opts options, outs [][]byte, stdout io.Writer) (err error) {
	if opts.allDir != "" {
		_, statErr := os.Stat(opts.allDir)
		if err := os.MkdirAll(opts.allDir, 0o755); err != nil {
			return fmt.Errorf("no se puede crear el directorio «%s»: %v", opts.allDir, cause(err))
		}
		if errors.Is(statErr, fs.ErrNotExist) {
			defer func() {
				if err != nil {
					os.Remove(opts.allDir)
				}
			}()
		}
	}

	var temps []string
	defer func() {
		if err != nil {
			for _, tmp := range temps {
				os.Remove(tmp)
			}
		}
	}()
	for i, t := range opts.targets {
		if t.path == "" {
			if _, err := stdout.Write(outs[i]); err != nil {
				return fmt.Errorf("no se puede escribir la salida: %v", err)
			}
			continue
		}
		tmp, err := writeTemp(t.path, outs[i])
		if err != nil {
			return fmt.Errorf("no se puede escribir «%s»: %v", t.path, err)
		}
		temps = append(temps, tmp)
	}

	// Todo escrito: los temporales pasan a ser los ficheros de salida.
	for _, t := range opts.targets {
		if t.path == "" {
			continue
		}
		if err := os.Rename(temps[0], t.path); err != nil {
			return fmt.Errorf("no se puede escribir «%s»: %v", t.path, cause(err))
		}
		temps = temps[1:]
	}

	return nil
}

// writeTemp escribe out en un fichero temporal nuevo junto a path y
// devuelve su nombre. Antes comprueba que path no es un directorio, porque
// el renombrado posterior fallaría y para entonces ya podría haber otras
// salidas escritas.
func writeTemp(path string, out []byte) (string, error) {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return "", errors.New("es un directorio")
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return "", cause(err)
	}
	_, err = f.Write(out)
	if err == nil {
		// CreateTemp crea el fichero solo legible por su dueño; las
		// salidas tienen los permisos habituales, como con os.WriteFile.
		err = f.Chmod(0o644)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", cause(err)
	}

	return f.Name(), nil
}

// cause devuelve la causa de un error del sistema de ficheros sin la ruta,
// que los mensajes del transformador ya muestran a su manera.
func cause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}

	return err
}
