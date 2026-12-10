prompt_version: v1
Analyze the extracted resume text and summarize skills, projects, education, and uncertainties.
Rules:
1. Only extract skills, technologies, projects, and education explicitly present in the text.
2. If text extraction looks truncated, garbled, or ambiguous, list those gaps in "uncertainties".
3. Never fabricate employment history, GPA, graduation dates, or quantitative metrics.
4. Respond strictly matching the provided JSON Schema.
