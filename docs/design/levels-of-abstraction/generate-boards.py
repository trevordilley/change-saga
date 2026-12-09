"""Generate proposed-design whiteboards using the currently supported grammar.

Run from the repository root. Output is staging input, never a production grammar
extension. Publish/check the two outputs with change-saga whiteboard commands.
"""
import json
from pathlib import Path

OUT = Path('.devswarm-temp/abstraction-design')
OUT.mkdir(parents=True, exist_ok=True)
COMMIT = '6241aae8'

styles = {
    'body': dict(fill='none', stroke='none', ink='@diagram-normal-ink', stroke_width=1, font_size=20),
    'entity': dict(fill='@diagram-blue-tint', stroke='@diagram-blue-accent', ink='@diagram-blue-ink', stroke_width=2, font_size=22),
    'runtime': dict(fill='@diagram-green-tint', stroke='@diagram-green-accent', ink='@diagram-green-ink', stroke_width=2, font_size=22),
}


def doc(w, h):
    return dict(version=1, width=w, height=h, styles=styles, elements=[])


def add(d, id, kind, x, y, w=0, h=0, **kw):
    e = dict(id=id, kind=kind, x=x, y=y, **kw)
    e.setdefault('style', 'normal')
    if w:
        e['width'] = w
    if h:
        e['height'] = h
    d['elements'].append(e)
    return e


def text(d, id, label, x, y, w, h, parent='', style='body'):
    return add(d, id, 'text', x, y, w, h, label=label, parent=parent, style=style, wrap=True)


def node(d, id, label, detail, x, y, w, h, parent='', shape='rect', style='normal'):
    return add(d, id, 'node', x, y, w, h, label=label, detail=detail, parent=parent, shape=shape, style=style, wrap=True)


def entity(d, id, label, fields, x, y, w=380):
    return add(d, id, 'node', x, y, w, 50+len(fields)*28, shape='entity', label=label,
               fields=[dict(name=f[0], type=f[1], **({'key':f[2]} if len(f)>2 else {})) for f in fields], style='entity')


def edge(d, id, a, b, label, points, *, parent='', head='arrow', tail='', line='solid', box=None):
    e = add(d, id, 'edge', 0, 0, **{'from': a, 'to': b}, label=label, parent=parent,
            points=[dict(x=x, y=y) for x,y in points], style='secondary', head=head, tail=tail, line=line)
    if box:
        e['label_box'] = dict(zip(('x','y','width','height'),box))
    return e


data = doc(1780, 1250)
text(data,'title','Proposed model: one drawing, many levels of detail',55,30,1660,65,style='title')
text(data,'intro','Logical embedded records, not new database tables. IDs carry meaning; names are editable. Crow’s feet show multiplicity. Blue = authored data.',55,105,1660,65)
entity(data,'document','Diagram document',[('identity','existing stable owner','pk'),('abstraction.levels','ordered Level[]'),('initial_level','optional Level ID','fk')],70,220,385)
entity(data,'level','Abstraction level',[('id','stable within document','pk'),('name','editable display text'),('zoom','positive, increasing anchor')],690,220,385)
entity(data,'element','Diagram element',[('id','existing local identity','pk'),('parent','geometry-only group ID','fk'),('expands','optional semantic target ID','fk'),('abstraction','optional VisibilityRange')],1280,220,420)
entity(data,'mapping','Frame level mapping',[('frame','existing instance owner','fk'),('source_level','pinned child level ID','fk'),('host_level','host document level ID','fk')],70,670,385)
entity(data,'range','Visibility range',[('owner','one element or connection','fk'),('from','first Level ID','fk'),('through','last Level ID','fk')],690,670,385)
entity(data,'connection','Connection element',[('id','same element record','pk'),('from','existing endpoint identity','fk'),('to','existing endpoint identity','fk'),('abstraction','optional VisibilityRange')],1280,670,420)
edge(data,'owns-levels','document','level','0, or 1–32',[(455,265),(690,265)],head='zero-or-many',tail='only-one',box=(480,220,190,40))
edge(data,'owns-elements','document','element','owns elements',[(260,220),(260,185),(1490,185),(1490,220)],head='zero-or-many',tail='only-one',box=(765,158,210,28))
edge(data,'element-range','element','range','one optional range',[(1280,335),(1190,335),(1190,570),(880,570),(880,670)],head='zero-or-one',tail='only-one',box=(950,525,250,35))
edge(data,'level-bounds','level','range','each bound refers to one level',[(880,354),(880,670)],head='zero-or-many',tail='only-one',box=(620,470,260,60))
edge(data,'connection-range','connection','range','one optional range',[(1280,748),(1075,748)],head='zero-or-one',tail='only-one',box=(1080,687,195,52))
edge(data,'frame-mappings','mapping','element','frame owner',[(455,738),(550,738),(550,865),(1755,865),(1755,310),(1700,310)],head='only-one',tail='zero-or-many',box=(580,820,200,35))
edge(data,'endpoints','connection','element','each endpoint',[(1510,670),(1510,382)],head='only-one',tail='zero-or-many',box=(1530,460,200,40))
edge(data,'expands','element','element','reveals contents of',[(1700,280),(1730,280),(1730,420),(1600,420),(1600,382)],head='zero-or-one',tail='zero-or-many',box=(1310,405,270,35))
text(data,'range-key','RANGE RULE\nOmitted range spans all levels. Frame range gates its entire source appearance. Geometric parent does not gate child paint.',65,920,510,150)
text(data,'expansion-key','EXPANSION RULE\nSummary and incoming diagrams share one world region. Ranges are adjacent; no cycles. A frame can expand a separate host summary.',635,920,510,165)
text(data,'mapping-key','COMPOSITION RULE\nNo map: freeze child opening level. A map covers every child level in order; clamp after its last anchor. Each frame appearance is independent.',1205,920,510,165)
text(data,'boundary','No metadata: 0 saved levels. Opted in: 1–32 named levels. One level still zooms normally. Preserve IDs and exact pins; reads never migrate.',65,1130,1640,65,style='caption')

runtime = doc(1820, 1530)
text(runtime,'title','Proposed camera: normal zoom with one or many levels',55,30,1700,65,style='title')
text(runtime,'intro','Blue = authored data and existing source seams. Green = derived runtime state. Arrows show proposed data flow; evidence below identifies current code.',55,105,1700,60)
add(runtime,'pipeline','group',45,205,1730,610,shape='section',label='Proposed projection — no writes on zoom',style='boundary',color='green')
node(runtime,'authored','Authored diagram','Named levels, ranges, stable IDs and pinned child sources',40,90,340,140,parent='pipeline',shape='document',style='entity')
node(runtime,'compiler','Resolve + compile','Instance paths, transforms, ranges, level mappings and endpoint index',465,90,340,140,parent='pipeline',style='runtime')
node(runtime,'projector','Project active scene','depth → opacity; edge opacity ≤ both endpoint opacities',890,90,340,140,parent='pipeline',style='runtime')
node(runtime,'scene','Browser presentation','Update SVG representation layers, controls and accessibility',1315,90,365,140,parent='pipeline',style='runtime')
edge(runtime,'resolve','authored','compiler','load',[(380,160),(465,160)],parent='pipeline',box=(385,115,75,35))
edge(runtime,'project','compiler','projector','index',[(805,160),(890,160)],parent='pipeline',box=(810,115,75,35))
edge(runtime,'paint','projector','scene','paint',[(1230,160),(1315,160)],parent='pipeline',box=(1235,115,75,35))
node(runtime,'camera','Reconciled camera + inputs','Home = initial anchor; Fit = explicit fit; resize retains center and world width',460,370,350,135,parent='pipeline',style='runtime')
node(runtime,'depth','Derived depth','R = viewport.width or document.width. Depth uses R / W; one level is constant.',890,370,340,135,parent='pipeline',style='runtime')
edge(runtime,'camera-depth','camera','depth','zoom',[(810,430),(890,430)],parent='pipeline',box=(815,385,75,35))
edge(runtime,'depth-project','depth','projector','depth + retained pan',[(1060,370),(1060,230)],parent='pipeline',box=(1080,260,220,70))
text(runtime,'no-write','PROPOSED: resize preserves center/W, including after Home/Fit. One level holds depth while geometry zooms. Reads never write.',40,530,1630,55,parent='pipeline',style='caption')
add(runtime,'baseline','group',45,880,1730,540,shape='section',label='Existing code seams — evidence at commit 6241aae8',style='boundary',color='blue')
e=node(runtime,'document-code','Document / Element','Explicit geometry, parent, endpoints, source pins and existing presentation metadata',45,90,490,150,parent='baseline',shape='document',style='entity')
e['evidence']=[dict(commit=COMMIT,path='internal/diagram/model.go',start=104,end=179,note='Current drawing fields; the proposed level registry and ranges are absent.')]
e=node(runtime,'composition-code','Resolved composition','Canonical instance paths retain bounds, transforms and connection endpoints',615,90,490,150,parent='baseline',style='entity')
e['evidence']=[dict(commit=COMMIT,path='internal/diagram/composition.go',start=75,end=110,note='Current Instance and Composition projection and existing bounded composition limits.')]
e=node(runtime,'camera-code','Reader camera','Pointer-anchored zoom and wheel normalization; plain scroll pans',1185,90,490,150,parent='baseline',style='entity')
e['evidence']=[dict(commit=COMMIT,path='internal/server/whiteboard_script.go',start=430,end=483,note='Existing camera/input path to reconcile.'),dict(commit=COMMIT,path='internal/server/whiteboard_script.go',start=381,end=438,note='Current Home/Fit use fitBox rather than exact abstraction anchors.'),dict(commit=COMMIT,path='internal/server/whiteboard_script.go',start=565,end=575,note='Current resize implicitly invokes Home/Fit; the proposed behavior must change it.')]
e=text(runtime,'integration-warning','PRECEDENCE\nCurrent visibility/detail_scale and focus choose detail. In abstraction mode, freeze detailed presentation and let ranges alone choose depth. Frame source gates differ from geometric parents.',45,295,1050,160,parent='baseline')
e['evidence']=[dict(commit=COMMIT,path='internal/server/whiteboard_script.go',start=267,end=289,note='Current frame culling and summary/detail decisions depend on focus and rendered scale.')]
e=text(runtime,'compatibility-warning','COMPATIBILITY GATE\nOld Sagas need no rewrite. Opt in per drawing; reads never migrate. Strict older readers may reject new metadata; never silently drop it.',1185,295,490,160,parent='baseline')
e['evidence']=[dict(commit=COMMIT,path='internal/diagram/model.go',start=230,end=246,note='Strict document decoding rejects fields absent from the current drawing structs.')]
text(runtime,'draft-boundary','Design study, not delivered behavior. See the approach essay for midpoint interaction ownership, static exports, frame mapping, compatibility, and verification questions.',55,1450,1710,60,style='caption')
for name, drawing in [('data-model',data),('runtime',runtime)]:
    (OUT/(name+'.json')).write_text(json.dumps(drawing,indent=2)+'\n')
    print(OUT/(name+'.json'))
