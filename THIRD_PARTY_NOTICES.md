# Third-party notices

This repository is a from-scratch **Go** port of two **MIT-licensed** upstream
projects. The Go code is not a verbatim copy of their JavaScript, but the
grammar coverage, layout algorithm and visual parameters follow them closely
enough that their notices are reproduced here.

## Mermaid

<https://github.com/mermaid-js/mermaid> — MIT

```
Copyright (c) 2014 - 2022 Knut Sveidqvist
```

Ported: 12.4.1 — the flowchart, sequence, class, state, ER, pie, gantt and
gitGraph parsers and renderers, plus the default palette and typography.

## dagre-d3-es

<https://github.com/tbo47/dagre-es> (published as `dagre-d3-es`) — MIT

```
Original dagre-d3 copyright: Copyright (c) 2013 Chris Pettitt
Original dagre copyright: Copyright (c) 2012-2014 Chris Pettitt
Original graphlib copyright: Copyright (c) 2012-2014 Chris Pettitt

Copyright (c) 2022-2024 Thibaut Lassalle, David Newell, Alois Klink,
Sidharth Vinod and dagre-es contributors
```

Ported: 7.0.14 — the layered (Sugiyama) layout: acyclic pass, ranking,
crossing reduction, coordinate assignment and the graphlib container. The
layout regression tests assert coordinates against reference output produced
by this version.

## License text

Both notices above are governed by the MIT license:

```
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Fonts

No font files are redistributed here. Labels are measured with a system font
when one is available, and otherwise with Go's built-in font
(`golang.org/x/image/font/gofont/goregular`), which is distributed under the
BSD-3-Clause license by the Go authors.
