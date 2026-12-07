package htmltok

import (
	"html"
	"strings"
	"unicode"

	"github.com/javieralvarezlo/html2graph/internal/token"
)

// isNameChar indica si c puede formar parte de un nombre de etiqueta o de
// atributo. El primer carácter, además, tiene que ser una letra.
func isNameChar(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("-_:.", c)
}

// namedEntity devuelve el carácter (o los dos caracteres) de la entidad con
// nombre name, sin '&' ni ';': cualquiera de las 2125 de HTML5 que terminan
// en ';' (amp, lt, euro, aacute…). La tabla es la del paquete html de la
// biblioteca estándar, la misma de los navegadores; html.UnescapeString se
// usa solo para buscar en ella, con la entidad completa y su ';'.
//
// UnescapeString admite además, por compatibilidad, las entidades antiguas
// sin ';' como prefijo de un nombre más largo («&notit;» da «¬it;»); aquí
// eso no es una entidad, y se reconoce porque el resultado conserva el ';'
// final (la única entidad que se decodifica como ';' es «semi»).
func namedEntity(name string) (string, bool) {
	ref := "&" + name + ";"
	decoded := html.UnescapeString(ref)
	if decoded == ref || name != "semi" && strings.HasSuffix(decoded, ";") {
		return "", false
	}

	return decoded, true
}

// readEntity lee la entidad que empieza en el '&' actual y devuelve su
// carácter. Si no es una entidad válida, consume solo el '&' y lo devuelve,
// de modo que la entidad queda como texto literal.
func readEntity(r *token.Reader) string {
	// El nombre son las letras, dígitos y '#' que siguen al '&', sin
	// consumirlos todavía.
	var name strings.Builder
	n := 1
	for {
		c, ok := r.PeekAt(n)
		if !ok || !(unicode.IsLetter(c) || unicode.IsDigit(c) || c == '#') {
			break
		}
		name.WriteRune(c)
		n++
	}

	// Detrás tiene que haber un ';' y el nombre tiene que ser una entidad.
	semicolon, _ := r.PeekAt(n)
	decoded, ok := decodeEntity(name.String())
	if semicolon != ';' || !ok {
		r.Next()
		return "&"
	}

	r.Skip(n + 1)

	return decoded
}

// decodeEntity devuelve el carácter de la entidad name (sin '&' ni ';'):
// una con nombre ("amp") o una numérica, decimal ("#233") o hexadecimal
// ("#xE9"). ok es falso si no es una entidad válida.
func decodeEntity(name string) (decoded string, ok bool) {
	if !strings.HasPrefix(name, "#") {
		return namedEntity(name)
	}

	digits, base := name[1:], 10
	if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
		digits, base = digits[1:], 16
	}
	if digits == "" {
		return "", false
	}

	// Se calcula el código cifra a cifra; solo se admiten cifras de la base
	// (ni signos ni espacios). Los ceros a la izquierda no cuentan, y en
	// cuanto el número se sale de Unicode se deja de acumular.
	code := 0
	for _, c := range digits {
		d := digitValue(c)
		if d < 0 || d >= base {
			return "", false
		}
		if code <= unicode.MaxRune {
			code = code*base + d
		}
	}

	// El carácter tiene que poder aparecer en un documento: las mismas
	// reglas que aplica el lector a los caracteres escritos tal cual.
	if !token.IsAllowed(rune(code)) {
		return "", false
	}

	return string(rune(code)), true
}

// digitValue devuelve el valor de la cifra hexadecimal c (0-15), o -1 si c
// no es una cifra.
func digitValue(c rune) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}

	return -1
}
