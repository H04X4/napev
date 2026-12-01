package ru.napev.app.core.util

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

fun plural(n: Int, one: String, few: String, many: String): String {
    val mod10 = n % 10
    val mod100 = n % 100
    return when {
        mod10 == 1 && mod100 != 11 -> one
        mod10 in 2..4 && mod100 !in 12..14 -> few
        else -> many
    }
}

fun songsWord(n: Int) = plural(n, "песня", "песни", "песен")

fun formatTime(ms: Long): String {
    val total = (ms / 1000).coerceAtLeast(0)
    return "%d:%02d".format(total / 60, total % 60)
}

private val timeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.forLanguageTag("ru"))

/** "в 00:00" in the person's local time for a server timestamp. */
fun localTime(iso: String): String = runCatching {
    OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault()).format(timeFormatter)
}.getOrDefault("00:00")

private val dayFormatter = DateTimeFormatter.ofPattern("d MMMM", Locale.forLanguageTag("ru"))

/** "только что", "5 мин назад", "вчера в 18:30", "12 сентября". */
fun relativeTime(iso: String): String = runCatching {
    val at = OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault())
    val now = java.time.ZonedDateTime.now()
    val minutes = java.time.Duration.between(at, now).toMinutes()
    val days = java.time.temporal.ChronoUnit.DAYS.between(at.toLocalDate(), now.toLocalDate())
    when {
        minutes < 1 -> "только что"
        minutes < 60 -> "$minutes мин назад"
        days == 0L -> "сегодня в ${at.format(timeFormatter)}"
        days == 1L -> "вчера в ${at.format(timeFormatter)}"
        else -> at.format(dayFormatter)
    }
}.getOrDefault("")

fun greeting(): String = when (java.time.LocalTime.now().hour) {
    in 5..11 -> "Доброе утро"
    in 12..16 -> "Добрый день"
    in 17..22 -> "Добрый вечер"
    else -> "Доброй ночи"
}

/** Lyrics carry model-friendly tags; show them in Russian. */
fun sectionLabel(tag: String): String {
    val t = tag.trim('[', ']').lowercase()
    return when {
        t.startsWith("verse") -> "Куплет" + t.removePrefix("verse").trimEnd().let { if (it.isBlank()) "" else " $it".replace("  ", " ") }
        t.startsWith("chorus") -> "Припев"
        t.startsWith("bridge") -> "Бридж"
        t.startsWith("intro") -> "Вступление"
        t.startsWith("outro") -> "Финал"
        else -> tag.trim('[', ']')
    }
}
