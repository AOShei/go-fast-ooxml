# Batch results

Written by `report.py` from the runs of `bench.sh`, 2026-12-04, on this checkout (go-fast-ooxml v0.13.1, go-fast-core v0.4.2). The method is in [`README.md`](README.md).

- **Wall** is the fastest of the repetitions, and **CPU** that run's user and system time. **Peak memory** is the median of the repetitions' peaks.
- **Failed** counts the files that raised an error or panicked.
- **Text** is the characters each tool gave. The tools write different things: the tab of an empty cell, a merged cell's text once or for each cell it covers.
- **Slowest file** is the longest single call.

### All 1,980 files, mixed

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| this library, GOGC=400 | 1 | 3.27 s | 3.43 s | 153 MB | 1980 | 1 | 101.9 | 0.12 s |
| this library, GOGC=200 | 1 | 3.39 s | 3.69 s | 89 MB | 1980 | 1 | 101.9 | 0.12 s |
| **this library** | 1 | 3.57 s | 4.16 s | 67 MB | 1980 | 1 | 101.9 | 0.12 s |
| kreuzberg | 1 | 10.23 s | 10.19 s | 2,902 MB | 1980 | 1 | 306.7 | 1.72 s |
| markitdown | 1 | 768.69 s | 766.05 s | 7,007 MB | 1980 | 6 | 125.6 | 60.00 s |
| this library, GOGC=400 | 24 | 0.39 s | 5.93 s | 893 MB | 1980 | 1 | 101.9 | 0.15 s |
| this library, GOGC=200 | 24 | 0.40 s | 6.25 s | 498 MB | 1980 | 1 | 101.9 | 0.17 s |
| **this library** | 24 | 0.46 s | 6.95 s | 348 MB | 1980 | 1 | 101.9 | 0.18 s |
| kreuzberg | 24 | 3.59 s | 21.82 s | 11,323 MB | 1980 | 1 | 306.7 | 3.12 s |
| markitdown | 24 | 112.91 s | 1086.15 s | 26,680 MB | 1980 | 6 | 125.6 | 60.00 s |

### Word: 1,411 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| **this library** | 1 | 1.57 s | 1.83 s | 34 MB | 1411 | 0 | 22.8 | 0.06 s |
| kreuzberg | 1 | 1.67 s | 1.66 s | 117 MB | 1411 | 0 | 25.1 | 0.17 s |
| docx-rs | 1 | 4.07 s | 4.05 s | 240 MB | 1411 | 4 | 22.5 | 0.33 s |
| docx2txt | 1 | 12.63 s | 12.57 s | 394 MB | 1411 | 0 | 23.1 | 1.42 s |
| python-docx | 1 | 16.14 s | 16.08 s | 1,098 MB | 1411 | 2 | 24.4 | 1.05 s |
| **this library** | 24 | 0.26 s | 2.98 s | 140 MB | 1411 | 0 | 22.8 | 0.15 s |
| kreuzberg | 24 | 0.34 s | 2.86 s | 438 MB | 1411 | 0 | 25.1 | 0.23 s |
| docx-rs | 24 | 0.78 s | 6.71 s | 952 MB | 1411 | 4 | 22.5 | 0.49 s |
| python-docx | 24 | 2.20 s | 25.69 s | 3,850 MB | 1411 | 2 | 24.4 | 1.39 s |
| docx2txt | 24 | 2.73 s | 20.13 s | 1,369 MB | 1411 | 0 | 23.1 | 1.72 s |

### Excel: 499 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| **this library** | 1 | 1.85 s | 2.14 s | 71 MB | 499 | 1 | 78.6 | 0.12 s |
| calamine | 1 | 4.30 s | 4.28 s | 1,622 MB | 499 | 1 | 280.3 | 0.62 s |
| kreuzberg | 1 | 9.74 s | 9.69 s | 2,894 MB | 499 | 1 | 281.2 | 1.56 s |
| openpyxl | 1 | 30.23 s | 30.10 s | 315 MB | 499 | 3 | 327.7 | 2.41 s |
| **this library** | 24 | 0.28 s | 3.62 s | 375 MB | 499 | 1 | 78.6 | 0.18 s |
| calamine | 24 | 1.16 s | 7.09 s | 6,644 MB | 499 | 1 | 280.3 | 1.06 s |
| kreuzberg | 24 | 3.46 s | 18.95 s | 11,768 MB | 499 | 1 | 281.2 | 3.13 s |
| openpyxl | 24 | 3.99 s | 46.17 s | 2,327 MB | 499 | 3 | 327.7 | 3.03 s |

### PowerPoint: 70 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| kreuzberg | 1 | 0.10 s | 0.10 s | 26 MB | 70 | 0 | 0.4 | 0.02 s |
| **this library** | 1 | 0.10 s | 0.12 s | 53 MB | 70 | 0 | 0.4 | 0.01 s |
| pptx-to-md | 1 | 0.17 s | 0.17 s | 13 MB | 70 | 0 | 0.5 | 0.02 s |
| python-pptx | 1 | 0.66 s | 0.66 s | 228 MB | 70 | 0 | 0.4 | 0.05 s |
| **this library** | 24 | 0.03 s | 0.24 s | 186 MB | 70 | 0 | 0.4 | 0.01 s |
| kreuzberg | 24 | 0.04 s | 0.27 s | 133 MB | 70 | 0 | 0.4 | 0.02 s |
| pptx-to-md | 24 | 0.04 s | 0.29 s | 76 MB | 70 | 0 | 0.5 | 0.02 s |
| python-pptx | 24 | 0.22 s | 2.99 s | 1,611 MB | 70 | 0 | 0.4 | 0.07 s |
