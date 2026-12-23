package health

import stringutil "github.com/luevano/mangal/v5/util/string"

// MisplacedPart is the Part of an L17 finding.
func MisplacedPart(volume, number float32) string {
	return "v" + stringutil.FormatFloat32(volume) + ":" + stringutil.FormatFloat32(number)
}

// L17: chapters a site also lists in a volume they don't fit (left out of it), one finding
// each, to put in by hand or dismiss.
func checkMisplaced(s *snapshot) []Finding {
	byID := map[int64]int{}
	for i, m := range s.mangas {
		byID[m.ID] = i
	}
	var out []Finding
	for _, x := range s.misplaced {
		i, ok := byID[x.Manga]
		if !ok {
			continue
		}
		f := Finding{Severity: Info, Subject: mangaSubject(s.mangas[i]), Part: MisplacedPart(x.Volume, x.Number),
			Fix: Fix{NoteCode: "health.note.misplaced"}}
		f.say("health.message.misplaced", map[string]string{"site": x.Site, "chapter": stringutil.FormatFloat32(x.Number), "volume": stringutil.FormatFloat32(x.Volume)})
		out = append(out, f)
	}
	return out
}
