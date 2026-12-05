package main

import (
	"testing"

	"github.com/javieralvarezlo/html2graph/internal/genconfig"
	"github.com/javieralvarezlo/html2graph/internal/rules"
)

// TestEquivalenciaConDefault comprueba que las reglas generadas desde
// config/todos.json (Rules, en rules_gen.go) son las de rules.Default: la
// misma acción para cada etiqueta de la configuración y para etiquetas que
// no están en ninguna categoría, el mismo modo de atributos y los mismos
// textos. Junto con TestEjemplosOK, que usa Rules, garantiza que generar el
// transformador principal no ha cambiado ninguna salida.
func TestEquivalenciaConDefault(t *testing.T) {
	cfg, _, err := genconfig.Load("../../config/todos.json")
	if err != nil {
		t.Fatal(err)
	}

	var tags []string
	for _, c := range cfg.Categorias {
		tags = append(tags, c.Etiquetas...)
	}
	if len(tags) == 0 {
		t.Fatal("config/todos.json no tiene etiquetas")
	}
	tags = append(tags, "x-y", "frameset", "blink", "custom-el", "marquee", "font", "svg:rect", "")

	var gen Rules
	def := rules.Default{}
	for _, tag := range tags {
		if got, want := gen.ElementAction(tag), def.ElementAction(tag); got != want {
			t.Errorf("ElementAction(%q) = %v; rules.Default da %v", tag, got, want)
		}
	}
	if got, want := gen.AttrMode(), def.AttrMode(); got != want {
		t.Errorf("AttrMode() = %v; rules.Default da %v", got, want)
	}
	if got, want := gen.IncludeText(), def.IncludeText(); got != want {
		t.Errorf("IncludeText() = %v; rules.Default da %v", got, want)
	}
}
