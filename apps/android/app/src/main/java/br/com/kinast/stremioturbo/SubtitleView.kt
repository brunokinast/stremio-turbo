package br.com.kinast.stremioturbo

import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.text.Layout
import android.text.SpannableStringBuilder
import android.text.StaticLayout
import android.text.TextPaint
import android.text.style.StyleSpan
import android.text.style.UnderlineSpan
import android.view.View

/**
 * Embedded text subtitles, drawn between the video and the UI: mpv can't draw them on the
 * mediacodec_embed path (it never touches the frame), but still decodes them and reports the
 * current line (sub-text/ass). Sized and placed like mpv's defaults, as the Windows app's mpv
 * 0.41 reports them (38 px font, 1.65 px outline, 19 px side and 34 px bottom margins, all at
 * 720p, scaled to the video's height), and following the UI's settings, which arrive as mpv
 * properties (sub-scale, sub-pos, colours, bold). The view covers the video's rectangle; on the
 * software path it's hidden, because mpv draws the subtitles itself.
 */
class SubtitleView(context: Context) : View(context) {
    private var runs: List<AssText.Run> = emptyList()
    private var scale = 1.0
    private var pos = 100.0
    private var bold = false
    private var textColor = Color.WHITE
    private var borderColor = Color.BLACK
    private var backColor = Color.TRANSPARENT

    private val fill = TextPaint(Paint.ANTI_ALIAS_FLAG)
    private val stroke = TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeJoin = Paint.Join.ROUND
    }
    private val box = Paint()

    fun setText(ass: String) {
        val parsed = AssText.parse(ass)
        if (parsed == runs) return
        runs = parsed
        invalidate()
    }

    fun setStyle(name: String, value: Any) {
        when (name) {
            "sub-scale" -> scale = (value as Number).toDouble()
            "sub-pos" -> pos = (value as Number).toDouble()
            "sub-bold" -> bold = value as Boolean
            "sub-color" -> textColor = parseColor(value as String, textColor)
            "sub-border-color" -> borderColor = parseColor(value as String, borderColor)
            "sub-back-color" -> backColor = parseColor(value as String, backColor)
        }
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        if (runs.isEmpty() || width == 0 || height == 0) return
        val unit = height / 720f * scale.toFloat()
        val text = SpannableStringBuilder()
        for (run in runs) {
            val start = text.length
            text.append(run.text)
            val style = when {
                (run.bold || bold) && run.italic -> Typeface.BOLD_ITALIC
                run.bold || bold -> Typeface.BOLD
                run.italic -> Typeface.ITALIC
                else -> null
            }
            style?.let { text.setSpan(StyleSpan(it), start, text.length, 0) }
            if (run.underline) text.setSpan(UnderlineSpan(), start, text.length, 0)
        }
        fill.textSize = 38f * unit
        fill.color = textColor
        stroke.textSize = fill.textSize
        stroke.strokeWidth = 1.65f * unit * 2 // the stroke straddles the glyph edge: 1.65 px outside
        stroke.color = borderColor
        val wrap = (width - 2 * 19f * unit).toInt().coerceAtLeast(1) // mpv's side margins
        fun layout(paint: TextPaint) = StaticLayout.Builder.obtain(text, 0, text.length, paint, wrap)
            .setAlignment(Layout.Alignment.ALIGN_CENTER).build()
        val outline = layout(stroke)
        val body = layout(fill)
        // sub-pos: 100 = the bottom (above mpv's bottom margin), 0 = the top.
        val bottom = height * (pos / 100.0).toFloat() - 34f * unit
        val top = (bottom - body.height).coerceAtLeast(0f)
        val left = (width - wrap) / 2f
        if (Color.alpha(backColor) > 0) {
            box.color = backColor
            for (line in 0 until body.lineCount) {
                val pad = 6f * unit
                canvas.drawRect(left + body.getLineLeft(line) - pad, top + body.getLineTop(line),
                    left + body.getLineRight(line) + pad, top + body.getLineBottom(line), box)
            }
        }
        canvas.save()
        canvas.translate(left, top)
        if (Color.alpha(borderColor) > 0) outline.draw(canvas)
        body.draw(canvas)
        canvas.restore()
    }

    companion object {
        /** mpv's colour strings: #RRGGBB or #AARRGGBB (what the UI sends). */
        fun parseColor(value: String, fallback: Int): Int {
            val hex = value.removePrefix("#")
            return when (hex.length) {
                6 -> hex.toLongOrNull(16)?.let { (0xFF000000 or it).toInt() }
                8 -> hex.toLongOrNull(16)?.toInt()
                else -> null
            } ?: fallback
        }
    }
}
