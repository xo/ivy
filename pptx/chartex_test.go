package pptx

import (
	"image"
	"strings"
	"testing"

	"github.com/xo/ivy/internal/fixture"
)

// TestChartExNoStyleArea checks that a chart of Office 2016 without a
// chart area of its own draws no chart area of its style part, as
// PowerPoint draws the charts of libreoffice/pptx/funnel-chart.pptx and
// libreoffice/pptx/forum-mso-de-138303.pptx.
func TestChartExNoStyleArea(t *testing.T) {
	frame := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="c"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		xfrm(100, 100, 300, 200, "") +
		`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chart xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex" r:id="rIdC1"/></a:graphicData></a:graphic></p:graphicFrame>`
	frame = strings.Replace(frame, "<a:xfrm>", "<p:xfrm>", 1)
	frame = strings.Replace(frame, "</a:xfrm>", "</p:xfrm>", 1)
	chart := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<cx:chartSpace xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex">` +
		`<cx:chartData><cx:data id="0"><cx:strDim type="cat"><cx:lvl ptCount="2"><cx:pt idx="0">a</cx:pt><cx:pt idx="1">b</cx:pt></cx:lvl></cx:strDim>` +
		`<cx:numDim type="val"><cx:lvl ptCount="2"><cx:pt idx="0">1</cx:pt><cx:pt idx="1">2</cx:pt></cx:lvl></cx:numDim></cx:data></cx:chartData>` +
		`<cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="funnel"><cx:dataId val="0"/></cx:series></cx:plotAreaRegion></cx:plotArea></cx:chart></cx:chartSpace>`
	style := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<cs:chartStyle xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:cs="http://schemas.microsoft.com/office/drawing/2012/chartStyle" id="381">` +
		`<cs:chartArea><cs:spPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></cs:spPr></cs:chartArea></cs:chartStyle>`
	rels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.microsoft.com/office/2011/relationships/chartStyle" Target="style1.xml"/></Relationships>`
	buf := (&fixture.PPTX{
		Slides: []fixture.PPTXSlide{{Shapes: frame}},
		Charts: []fixture.Entry{
			{Name: "chartEx1.xml", Data: []byte(chart)},
			{Name: "style1.xml", Data: []byte(style)},
			{Name: "_rels/chartEx1.xml.rels", Data: []byte(rels)},
		},
	}).Bytes()
	img := render(t, buf, 0)
	if n := count(img, image.Rect(100, 100, 400, 300), red, 40); n > 0 {
		t.Errorf("expected no fill of the chart area of the style, got %d red pixels", n)
	}
}
