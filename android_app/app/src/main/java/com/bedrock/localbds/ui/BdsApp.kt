package com.bedrock.localbds.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Dashboard
import androidx.compose.material.icons.outlined.Public
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import com.bedrock.localbds.core.AppController

private data class TabItem(val label: String, val icon: androidx.compose.ui.graphics.vector.ImageVector)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BdsApp(controller: AppController) {
    var selectedTab by rememberSaveable { mutableStateOf(0) }
    val tabs = listOf(
        TabItem("Dashboard", Icons.Outlined.Dashboard),
        TabItem("Console", Icons.Outlined.Terminal),
        TabItem("Settings", Icons.Outlined.Settings),
        TabItem("Worlds & Packs", Icons.Outlined.Public),
    )
    Scaffold(
        containerColor = Color(0xFF0E1216),
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text("BDS Local Controller", fontWeight = FontWeight.SemiBold)
                        Text(
                            "Bedrock server • arm64/armv7 • root helper",
                            style = androidx.compose.material3.MaterialTheme.typography.labelSmall,
                            color = Color(0xFF9FB0C0),
                        )
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = Color(0xFF10161C)),
            )
        },
        bottomBar = {
            NavigationBar(containerColor = Color(0xFF10161C)) {
                tabs.forEachIndexed { index, tab ->
                    NavigationBarItem(
                        selected = selectedTab == index,
                        onClick = { selectedTab = index },
                        icon = { Icon(tab.icon, contentDescription = tab.label) },
                        label = { Text(tab.label, maxLines = 1) },
                    )
                }
            }
        },
    ) { padding ->
        Column(modifier = Modifier.fillMaxSize().padding(padding)) {
            when (selectedTab) {
                0 -> DashboardScreen(controller)
                1 -> ConsoleScreen(controller)
                2 -> SettingsScreen(controller)
                else -> WorldsScreen(controller)
            }
        }
    }
}
