package alias

import (
	other "github.com/ripta/utilicue/pkg/cue2go/testdata/dep"
)

// dep takes the name that the import would otherwise use.
#dep: {
	name: string
}

#Alias: {
	local:       #dep
	imported:    other.#Thing
	"optional"?: other.#Thing
	things: [...other.#Thing]
	by_name: [string]: other.#Thing
	any_map: [string]: _
	any_list: [..._]
}
