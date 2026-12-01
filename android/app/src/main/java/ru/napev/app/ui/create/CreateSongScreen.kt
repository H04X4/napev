package ru.napev.app.ui.create

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.EditNote
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import ru.napev.app.core.designsystem.components.NapevTextField
import ru.napev.app.core.designsystem.components.PrimaryButton
import ru.napev.app.core.designsystem.components.Section
import ru.napev.app.core.designsystem.components.SelectChip
import ru.napev.app.core.designsystem.components.Vinyl
import ru.napev.app.core.designsystem.theme.NapevTheme
import ru.napev.app.core.util.localTime
import ru.napev.app.core.util.songsWord
import ru.napev.app.di.appViewModel
import ru.napev.app.domain.Balance
import ru.napev.app.ui.common.OccasionCard
import ru.napev.app.ui.paywall.PaywallSheet

private val relations = listOf("маме", "папе", "любимой", "любимому", "подруге", "другу", "сестре", "брату", "бабушке", "дедушке", "ребёнку", "коллеге", "учителю")

@Composable
fun CreateSongScreen(
    initialOccasion: String,
    retryOf: String,
    onClose: () -> Unit,
    onCreated: (String) -> Unit,
) {
    val vm = appViewModel(key = "create-$initialOccasion-$retryOf") { CreateViewModel(it, initialOccasion, retryOf) }
    val c = NapevTheme.colors
    val balance by vm.balance.collectAsState()

    BackHandler { if (!vm.back()) onClose() }

    Column(
        Modifier
            .fillMaxSize()
            .background(c.background)
            .statusBarsPadding()
            .navigationBarsPadding()
            .imePadding(),
    ) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = { if (!vm.back()) onClose() }) {
                Icon(
                    if (vm.step == 0) Icons.Rounded.Close else Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = if (vm.step == 0) "Закрыть" else "Назад",
                    tint = c.ink,
                )
            }
            StepProgress(step = vm.step, modifier = Modifier.weight(1f).padding(horizontal = 12.dp))
            Text("${vm.step + 1} из 3", style = NapevTheme.type.footnote, color = c.inkSecondary, modifier = Modifier.padding(end = 12.dp))
        }

        AnimatedContent(
            targetState = vm.step,
            transitionSpec = {
                val forward = targetState > initialState
                (slideInHorizontally { if (forward) it / 3 else -it / 3 } + fadeIn()) togetherWith
                    (slideOutHorizontally { if (forward) -it / 3 else it / 3 } + fadeOut())
            },
            modifier = Modifier.weight(1f),
            label = "create-step",
        ) { step ->
            Column(
                Modifier
                    .fillMaxHeight()
                    .verticalScroll(rememberScrollState())
                    .padding(horizontal = 16.dp),
            ) {
                when (step) {
                    0 -> StepRecipient(vm)
                    1 -> StepSound(vm)
                    else -> StepWords(vm, balance)
                }
                Spacer(Modifier.height(24.dp))
            }
        }

        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
            val message = vm.error ?: vm.stepHint
            if (message != null) {
                Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
                    if (vm.error != null) {
                        Icon(Icons.Rounded.ErrorOutline, contentDescription = null, tint = c.danger, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(6.dp))
                    }
                    Text(message, style = NapevTheme.type.footnote, color = if (vm.error != null) c.danger else c.inkSecondary)
                }
            }
            PrimaryButton(
                text = if (vm.step < 2) "Дальше" else "Создать песню",
                icon = if (vm.step == 2) Icons.Rounded.AutoAwesome else null,
                onClick = { vm.next(onCreated) },
                enabled = vm.canContinue,
                loading = vm.submitting,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }

    if (vm.showPaywall) {
        PaywallSheet(onDismiss = { vm.showPaywall = false }, onPurchased = { vm.showPaywall = false })
    }
}

@Composable
private fun StepProgress(step: Int, modifier: Modifier) {
    val c = NapevTheme.colors
    Row(modifier, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        repeat(3) { i ->
            val fill by animateFloatAsState(if (i <= step) 1f else 0f, label = "progress")
            Box(Modifier.weight(1f).height(4.dp).clip(RoundedCornerShape(2.dp)).background(c.surfaceSunken)) {
                Box(Modifier.fillMaxWidth(fill).fillMaxHeight().background(c.accent))
            }
        }
    }
}

@Composable
private fun StepTitle(title: String, subtitle: String) {
    Column(Modifier.padding(top = 12.dp, bottom = 20.dp, start = 4.dp, end = 4.dp)) {
        Text(title, style = NapevTheme.type.largeTitle, color = NapevTheme.colors.ink)
        Spacer(Modifier.height(6.dp))
        Text(subtitle, style = NapevTheme.type.subhead, color = NapevTheme.colors.inkSecondary)
    }
}

@Composable
private fun Label(text: String) {
    Text(text, style = NapevTheme.type.headline, color = NapevTheme.colors.ink, modifier = Modifier.padding(start = 4.dp, top = 20.dp, bottom = 10.dp))
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun StepRecipient(vm: CreateViewModel) {
    val catalog by vm.catalog.collectAsState()
    StepTitle("Для кого песня?", "Имя прозвучит в припеве. Пишите так, как вы обращаетесь к человеку.")
    NapevTextField(
        value = vm.name,
        onValueChange = { vm.name = it },
        label = "Имя",
        placeholder = "Например, Анна или Мама",
        maxLength = 40,
        keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
    )
    Label("Кто это для вас")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        relations.forEach { r ->
            SelectChip(r, selected = vm.relation == r, onClick = { vm.relation = if (vm.relation == r) "" else r })
        }
    }
    Label("Повод")
    catalog.occasions.chunked(2).forEach { row ->
        Row(Modifier.fillMaxWidth().padding(bottom = 10.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            row.forEach { item ->
                val selected = vm.occasion == item.slug
                Box(
                    Modifier
                        .weight(1f)
                        .height(104.dp)
                        .then(if (selected) Modifier.border(3.dp, NapevTheme.colors.accent, RoundedCornerShape(22.dp)) else Modifier),
                ) {
                    OccasionCard(item, onClick = { vm.occasion = item.slug }, compact = true, modifier = Modifier.fillMaxSize().padding(if (selected) 5.dp else 0.dp))
                }
            }
            if (row.size == 1) Spacer(Modifier.weight(1f))
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun StepSound(vm: CreateViewModel) {
    val catalog by vm.catalog.collectAsState()
    StepTitle("Как она звучит?", "Жанр, голос и настроение. Можно оставить как есть — получится весёлый поп.")
    Label("Жанр")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        catalog.genres.forEach { g -> SelectChip(g.title, selected = vm.genre == g.slug, onClick = { vm.genre = g.slug }, emoji = g.emoji) }
    }
    Label("Голос")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        catalog.voices.forEach { v -> SelectChip(v.title, selected = vm.voice == v.slug, onClick = { vm.voice = v.slug }, emoji = v.emoji) }
    }
    Label("Настроение")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        catalog.moods.forEach { m -> SelectChip(m.title, selected = vm.mood == m.slug, onClick = { vm.mood = m.slug }, emoji = m.emoji) }
    }
}

@Composable
private fun StepWords(vm: CreateViewModel, balance: Balance?) {
    val c = NapevTheme.colors
    val catalog by vm.catalog.collectAsState()
    val occasion = catalog.occasion(vm.occasion)
    StepTitle("О чём споём?", "Пара фактов делает песню по-настоящему личной.")

    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        ModeCard("Напишет ИИ", "По вашему рассказу", Icons.Rounded.AutoAwesome, selected = !vm.ownLyrics, onClick = { vm.ownLyrics = false }, modifier = Modifier.weight(1f))
        ModeCard("Свой текст", "Споём ваши слова", Icons.Rounded.EditNote, selected = vm.ownLyrics, onClick = { vm.ownLyrics = true }, modifier = Modifier.weight(1f))
    }
    Spacer(Modifier.height(16.dp))

    if (vm.ownLyrics) {
        NapevTextField(
            value = vm.lyrics,
            onValueChange = { vm.lyrics = it },
            label = "Текст песни",
            placeholder = "Куплет, припев… Каждая строка — с новой строки",
            singleLine = false,
            minLines = 8,
            maxLength = 3000,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
        )
    } else {
        NapevTextField(
            value = vm.details,
            onValueChange = { vm.details = it },
            label = "Расскажите о человеке",
            placeholder = "Любит горы и котов, смеётся громче всех, в этом году стала мамой…",
            singleLine = false,
            minLines = 5,
            maxLength = 600,
            hint = "Необязательно, но так песня получится точнее. Не пишите адреса и телефоны.",
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
        )
    }

    Spacer(Modifier.height(20.dp))
    Section {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Vinyl(occasion?.colorFrom ?: "#FF5F6D", occasion?.colorTo ?: "#FFC371", occasion?.emoji ?: "🎵", size = 64.dp)
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Text(vm.name.ifBlank { "Без имени" }, style = NapevTheme.type.headline, color = c.ink)
                val summary = listOfNotNull(occasion?.title, catalog.genre(vm.genre)?.title, catalog.voice(vm.voice)?.title?.let { "$it голос" }, catalog.mood(vm.mood)?.title)
                Text(summary.joinToString(" · "), style = NapevTheme.type.footnote, color = c.inkSecondary)
            }
        }
        Spacer(Modifier.height(12.dp))
        Box(Modifier.fillMaxWidth().height(0.5.dp).background(c.separator))
        Spacer(Modifier.height(12.dp))
        CostLine(balance)
    }
}

@Composable
private fun CostLine(balance: Balance?) {
    val c = NapevTheme.colors
    val (title, subtitle, color) = when {
        balance == null -> Triple("Считаем стоимость…", "", c.inkSecondary)
        balance.freeLeftToday > 0 -> Triple(
            "Бесплатно",
            "Сегодня осталось ${balance.freeLeftToday} из ${balance.freeDailyLimit}",
            c.success,
        )
        balance.paidCredits > 0 -> Triple(
            "1 песня из пакета",
            "Останется ${balance.paidCredits - 1} ${songsWord(balance.paidCredits - 1)}",
            c.accentText,
        )
        else -> Triple(
            "Бесплатные на сегодня закончились",
            "Новые появятся в ${localTime(balance.resetsAt)} или купите пакет",
            c.warning,
        )
    }
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(Modifier.size(10.dp).clip(RoundedCornerShape(50)).background(color))
        Spacer(Modifier.width(10.dp))
        Column {
            Text(title, style = NapevTheme.type.headline, color = c.ink)
            if (subtitle.isNotBlank()) Text(subtitle, style = NapevTheme.type.footnote, color = c.inkSecondary)
        }
    }
}

@Composable
private fun ModeCard(title: String, subtitle: String, icon: ImageVector, selected: Boolean, onClick: () -> Unit, modifier: Modifier) {
    val c = NapevTheme.colors
    Column(
        modifier
            .clip(RoundedCornerShape(18.dp))
            .background(if (selected) c.accentSoft else c.surface)
            .border(if (selected) 1.5.dp else 1.dp, if (selected) c.accent else c.separator, RoundedCornerShape(18.dp))
            .selectable(selected = selected, onClick = onClick, role = Role.RadioButton)
            .padding(14.dp),
    ) {
        Icon(icon, contentDescription = null, tint = if (selected) c.accentText else c.inkSecondary)
        Spacer(Modifier.height(10.dp))
        Text(title, style = NapevTheme.type.headline, color = c.ink)
        Text(subtitle, style = NapevTheme.type.footnote, color = c.inkSecondary)
    }
}
