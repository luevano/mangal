package library

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// ComicInfoField is a change to a ComicInfo.xml element: Set is its new text given the
// old one ("" when it has none); "" removes it.
type ComicInfoField struct {
	Name string
	Set  func(old string) string
}

// comicInfoOrder is the ComicInfo.xsd v2.0 sequence: an element added goes after the last
// of those before it the file has.
var comicInfoOrder = []string{"Title", "Series", "Number", "Count", "Volume", "AlternateSeries", "AlternateNumber", "AlternateCount",
	"Summary", "Notes", "Year", "Month", "Day", "Writer", "Penciller", "Inker", "Colorist", "Letterer", "CoverArtist", "Editor",
	"Translator", "Publisher", "Imprint", "Genre", "Tags", "Web", "PageCount", "LanguageISO", "Format", "BlackAndWhite", "Manga",
	"Characters", "Teams", "Locations", "ScanInformation", "StoryArc", "StoryArcNumber", "SeriesGroup", "AgeRating", "Pages",
	"CommunityRating", "MainCharacterOrTeam", "Review", "GTIN"}

// before are the schema's elements before name, none for one it doesn't know.
func before(name string) []string {
	return comicInfoOrder[:max(slices.Index(comicInfoOrder, name), 0)]
}

// comicInfoData is the ComicInfo.xml of the download, false when it isn't a zip with one.
func comicInfoData(fsys afero.Fs, dl storage.Download) ([]byte, bool, error) {
	if dl.Format != libmangal.FormatCBZ.String() && dl.Format != libmangal.FormatZIP.String() {
		return nil, false, nil
	}
	f, err := fsys.Open(dl.Path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		// not a zip after all
		return nil, false, nil
	}
	for _, zf := range zr.File {
		if zf.Name != metadata.FilenameComicInfoXML {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, false, err
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		return data, err == nil, err
	}
	return nil, false, nil
}

// hasComicInfo is true when the download is a zip with a ComicInfo.xml.
func hasComicInfo(fsys afero.Fs, dl storage.Download) (bool, error) {
	_, ok, err := comicInfoData(fsys, dl)
	return ok, err
}

// comicInfoTexts are the texts of the ComicInfo.xml's elements (the root's children).
func comicInfoTexts(data []byte) (map[string]string, error) {
	var doc struct {
		Fields []struct {
			XMLName xml.Name
			Text    string `xml:",chardata"`
		} `xml:",any"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("read %s: %w", metadata.FilenameComicInfoXML, err)
	}
	texts := map[string]string{}
	for _, f := range doc.Fields {
		texts[f.XMLName.Local] = f.Text
	}
	return texts, nil
}

// replaceFile puts a new version of the file from at to (from itself, or its new name),
// never over it: write writes it in the trash batch's dir, the original (if there's one)
// goes to the trash, the new one into place, so undoing the moves puts the original back.
// move moves a file (recording how to undo it).
func (f Files) replaceFile(batch, dir, from, to string, write func(staged string) error, move func(a, b string) error) error {
	staged, err := freeName(f.FS, inTrash(f.Root, filepath.Join(batch, dir), to), false, nil)
	if err != nil {
		return err
	}
	if err := mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir); err != nil {
		return err
	}
	if err := write(staged); err != nil {
		return errors.Join(err, removeIfExists(f.FS, staged))
	}
	if exists, err := afero.Exists(f.FS, from); err != nil {
		return errors.Join(err, f.FS.Remove(staged))
	} else if exists {
		trashed, err := freeName(f.FS, inTrash(f.Root, batch, from), false, nil)
		if err != nil {
			return errors.Join(err, f.FS.Remove(staged))
		}
		if err := move(from, trashed); err != nil {
			return errors.Join(err, f.FS.Remove(staged))
		}
	}
	if err := move(staged, to); err != nil {
		return errors.Join(err, f.FS.Remove(staged))
	}
	return nil
}

// mover moves files for a change made of several moves, undo moving them back.
type mover struct {
	ctx   context.Context
	files Files
	moves [][2]string
}

func (m *mover) mv(a, b string) error {
	// only the case changes, on a case-insensitive filesystem
	if sameFile(m.files.FS, a, b) {
		return renameCase(m.files.FS, m.files.Journal, a, b)
	}
	return moveFile(m.ctx, m.files.FS, m.files.Journal, a, b, m.files.Modes)
}

func (m *mover) move(a, b string) error {
	if err := m.mv(a, b); err != nil {
		return err
	}
	m.moves = append(m.moves, [2]string{a, b})
	return nil
}

// fail is err after moving back what was moved.
func (m *mover) fail(err error) error {
	for _, mv := range slices.Backward(m.moves) {
		if uErr := m.mv(mv[1], mv[0]); uErr != nil {
			return fmt.Errorf("%w (and moving it back: %w)", err, uErr)
		}
	}
	m.moves = nil
	return err
}

func removeIfExists(fsys afero.Fs, path string) error {
	if err := fsys.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// writeComicInfoZip writes the zip from to the new file to, its ComicInfo.xml's fields
// changed: the other entries are copied as they are, not recompressed.
func writeComicInfoZip(fsys afero.Fs, from, to string, fields []ComicInfoField, mode os.FileMode) error {
	in, err := fsys.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(in, info.Size())
	if err != nil {
		return fmt.Errorf("read %s: %w", from, err)
	}
	out, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	err = copyComicInfoZip(zr, zw, fields)
	if err == nil {
		err = zw.Close()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", to, err)
	}
	return nil
}

func copyComicInfoZip(zr *zip.Reader, zw *zip.Writer, fields []ComicInfoField) error {
	for _, f := range zr.File {
		if f.Name != metadata.FilenameComicInfoXML {
			if err := zw.Copy(f); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if data, err = setComicInfo(data, fields); err != nil {
			return err
		}
		fh := f.FileHeader
		fh.CRC32, fh.CompressedSize64, fh.UncompressedSize64 = 0, 0, 0
		w, err := zw.CreateHeader(&fh)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return zw.SetComment(zr.Comment)
}

// setComicInfo is the ComicInfo.xml with the fields changed (setComicInfoElement).
func setComicInfo(data []byte, fields []ComicInfoField) ([]byte, error) {
	var err error
	for _, f := range fields {
		if data, err = setComicInfoElement(data, f); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// setComicInfoElement is the ComicInfo.xml with the text of the field's element set, the
// rest byte for byte (a read and Marshal would drop what libmangal doesn't know or write):
// a missing element is added after the last of those the schema has before it there is,
// else first; an empty text removes it.
func setComicInfoElement(data []byte, field ComicInfoField) ([]byte, error) {
	name := field.Name
	read := func(err error) error { return fmt.Errorf("read %s: %w", metadata.FilenameComicInfoXML, err) }
	elem := func(text string) ([]byte, error) {
		var b bytes.Buffer
		fmt.Fprintf(&b, "<%s>", name)
		err := xml.EscapeText(&b, []byte(text))
		fmt.Fprintf(&b, "</%s>", name)
		return b.Bytes(), err
	}
	after := before(name)
	d := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	rootEnd, afterEnd := int64(-1), int64(-1)
	for {
		start := d.InputOffset()
		tok, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, read(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				rootEnd = d.InputOffset()
			}
			if depth != 2 {
				continue
			}
			var text strings.Builder
			for depth > 1 {
				tok, err := d.RawToken()
				if err != nil {
					return nil, read(err)
				}
				switch tok := tok.(type) {
				case xml.StartElement:
					depth++
				case xml.EndElement:
					depth--
				case xml.CharData:
					if depth == 2 {
						text.Write(tok)
					}
				}
			}
			switch {
			case t.Name.Local == name:
				text := field.Set(text.String())
				if text == "" {
					// with the indentation before it
					head := bytes.TrimRight(data[:start], " \t")
					if !bytes.HasSuffix(head, []byte("\n")) {
						head = data[:start]
					} else {
						head = head[:len(head)-1]
					}
					return slices.Concat(head, data[d.InputOffset():]), nil
				}
				e, err := elem(text)
				if err != nil {
					return nil, err
				}
				return slices.Concat(data[:start], e, data[d.InputOffset():]), nil
			case slices.Contains(after, t.Name.Local):
				afterEnd = d.InputOffset()
			}
		case xml.EndElement:
			depth--
		}
	}
	if rootEnd < 0 {
		return nil, fmt.Errorf("%s has no root element", metadata.FilenameComicInfoXML)
	}
	text := field.Set("")
	if text == "" {
		return data, nil
	}
	at := rootEnd
	if afterEnd >= 0 {
		at = afterEnd
	}
	e, err := elem(text)
	if err != nil {
		return nil, err
	}
	// indented as libmangal writes it
	return slices.Concat(data[:at], []byte("\n  "), e, data[at:]), nil
}
