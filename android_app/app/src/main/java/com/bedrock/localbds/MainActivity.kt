package com.bedrock.localbds

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.bedrock.localbds.core.AppController
import com.bedrock.localbds.ui.BdsApp
import com.bedrock.localbds.ui.theme.BdsTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val controller = AppController(applicationContext)
        setContent {
            BdsTheme {
                BdsApp(controller)
            }
        }
    }
}
