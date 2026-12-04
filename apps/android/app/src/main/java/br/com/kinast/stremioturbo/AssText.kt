package br.com.kinast.stremioturbo

/**
 * mpv's `sub-text/ass` (the current subtitle line with its inline ASS tags; mpv turns SRT's
 * <i>/<b>/<u> into these too) as plain runs with the styling the overlay draws: italic, bold,
 * underline. Other tags (positioning, colours, animation) are dropped: styled ASS comes after
 * the trip (docs/roadmap/android.md, item 10).
 */
object AssText {
    data class Run(val text: String, val italic: Boolean = false, val bold: Boolean = false, val underline: Boolean = false)

    fun parse(ass: String): List<Run> {
        val runs = mutableListOf<Run>()
        var italic = false
        var bold = false
        var underline = false
        val text = StringBuilder()
        fun flush() {
            if (text.isNotEmpty()) runs += Run(text.toString(), italic, bold, underline)
            text.clear()
        }
        var i = 0
        while (i < ass.length) {
            val c = ass[i]
            when {
                c == '{' && ass.indexOf('}', i) > 0 -> {
                    val end = ass.indexOf('}', i)
                    val block = ass.substring(i + 1, end)
                    flush()
                    for (tag in block.split('\\').drop(1)) {
                        when {
                            tag.startsWith("i") && tag.drop(1).all { it.isDigit() } -> italic = tag.drop(1).let { it.isNotEmpty() && it != "0" }
                            tag.startsWith("b") && tag.drop(1).all { it.isDigit() } -> bold = tag.drop(1).let { it.isNotEmpty() && it != "0" }
                            tag.startsWith("u") && tag.drop(1).all { it.isDigit() } -> underline = tag.drop(1).let { it.isNotEmpty() && it != "0" }
                            tag == "r" || tag.startsWith("r") -> { italic = false; bold = false; underline = false }
                        }
                    }
                    i = end + 1
                    continue
                }
                c == '\\' && i + 1 < ass.length && ass[i + 1] == 'N' -> { text.append('\n'); i += 2; continue }
                c == '\\' && i + 1 < ass.length && ass[i + 1] == 'n' -> { text.append(' '); i += 2; continue }
                c == '\\' && i + 1 < ass.length && ass[i + 1] == 'h' -> { text.append(' '); i += 2; continue }
                else -> text.append(c)
            }
            i++
        }
        flush()
        return runs
    }
}
