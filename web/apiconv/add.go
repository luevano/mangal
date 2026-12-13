package apiconv

import (
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// AddRequest is the add as the API takes it, with the apply fields.
func AddRequest(r core.AddReq, f apiv1.ApplyFields) apiv1.AddLibraryRequest {
	out := apiv1.AddLibraryRequest{Provider: r.Provider, MangaId: r.MangaID, WatchFrom: r.WatchFrom, WatchGaps: r.WatchGaps,
		Expect: f.Expect, Force: f.Force, Confirm: f.Confirm}
	out.Processing = Processing(r.Processing)
	if r.Bindings != nil {
		list := make([]apiv1.AddBinding, len(r.Bindings))
		for i, b := range r.Bindings {
			list[i] = apiv1.AddBinding{Source: string(b.Source), Id: b.ID}
			if b.Origin != "" {
				list[i].Origin = new(b.Origin)
			}
			if b.Score != 0 {
				list[i].Score = new(b.Score)
			}
			if b.Approved {
				list[i].Approved = new(true)
			}
			if b.Primary {
				list[i].Primary = new(true)
			}
		}
		out.Bindings = &list
	}
	if r.Watch != "" {
		out.Watch = new(apiv1.AddLibraryRequestWatch(r.Watch))
	}
	if r.WatchSchedule != "" {
		out.WatchSchedule = new(r.WatchSchedule)
	}
	if r.Download != "" {
		out.Download = new(r.Download)
	}
	if r.AsSourceOf != 0 {
		out.AsSourceOf = new(r.AsSourceOf)
	}
	return out
}

// AddRequestOf is the API's add as core's: bindings left out stay nil (the plan picks them).
func AddRequestOf(b apiv1.AddLibraryRequest) core.AddReq {
	r := core.AddReq{Provider: b.Provider, MangaID: b.MangaId, Watch: string(deref(b.Watch)), WatchFrom: b.WatchFrom,
		WatchSchedule: deref(b.WatchSchedule), WatchGaps: b.WatchGaps, Download: deref(b.Download),
		AsSourceOf: deref(b.AsSourceOf)}
	if b.Bindings != nil {
		r.Bindings = make([]core.Binding, len(*b.Bindings))
		for i, x := range *b.Bindings {
			r.Bindings[i] = core.Binding{Source: metadata.IDCode(x.Source), ID: x.Id, Origin: string(deref(x.Origin)), Score: deref(x.Score),
				Approved: deref(x.Approved), Primary: deref(x.Primary)}
		}
	}
	r.Processing = ProcessingOf(b.Processing)
	return r
}
