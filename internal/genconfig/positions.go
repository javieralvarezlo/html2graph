package genconfig

import "github.com/javieralvarezlo/html2graph/internal/token"

// positionRecorder envuelve un tokenizer JSON y apunta, en orden, la
// posición de cada token que crea un nodo en el parser: llaves y corchetes
// de apertura, cadenas (claves y valores), números, true, false y null. Los
// dos puntos, las comas y los cierres no crean nodo y no se apuntan.
//
// El parser JSON crea exactamente un nodo por cada uno de esos tokens, en el
// momento de leerlo, y numera los nodos en orden de creación desde 0. Por
// tanto, si el documento es correcto, el nodo con ID i nació en el i-ésimo
// token apuntado, y positions[i] es la línea y la columna de su clave o de
// su valor en el fichero. Así se obtienen posiciones para los errores de la
// configuración sin que el parser ni el modelo tengan que guardarlas.
type positionRecorder struct {
	t         token.Tokenizer
	positions []position
}

// position es una línea y una columna del fichero, desde 1.
type position struct {
	line, col int
}

// createsNode son las clases de token que crean un nodo en el parser JSON.
var createsNode = map[token.Kind]bool{
	token.LBrace:   true,
	token.LBracket: true,
	token.String:   true,
	token.Number:   true,
	token.True:     true,
	token.False:    true,
	token.Null:     true,
}

// Comprobación en compilación de que positionRecorder es un tokenizer.
var _ token.Tokenizer = (*positionRecorder)(nil)

// Next devuelve el siguiente token del tokenizer envuelto, tal cual, y
// apunta su posición si crea un nodo.
func (r *positionRecorder) Next() (token.Token, error) {
	tok, err := r.t.Next()
	if err == nil && createsNode[tok.Kind] {
		r.positions = append(r.positions, position{tok.Line, tok.Col})
	}

	return tok, err
}
