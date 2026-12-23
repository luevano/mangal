package afs

import (
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/spf13/afero"
)

var Afero = afero.Afero{
	// with the chapters packed in volume files (MANGA-149)
	Fs: volfile.New(afero.NewOsFs()),
}
