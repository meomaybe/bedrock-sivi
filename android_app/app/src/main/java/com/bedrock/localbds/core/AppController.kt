package com.bedrock.localbds.core

import android.content.Context
import com.bedrock.localbds.data.OffsetsRepository
import com.bedrock.localbds.data.PackManager
import com.bedrock.localbds.data.ServerPropertiesRepository
import com.bedrock.localbds.data.WorldImporter
import com.bedrock.localbds.data.WorldManager
import com.bedrock.localbds.root.BdsRootClient

/** Shared singletons (manual DI) used by all Compose screens. */
class AppController(context: Context) {
    val appContext: Context = context.applicationContext
    val client = BdsRootClient(appContext)
    val propsRepo = ServerPropertiesRepository(appContext, client)
    val offsetsRepo = OffsetsRepository(appContext, client)
    val worldManager = WorldManager(client, propsRepo)
    val packManager = PackManager(client)
    val importer = WorldImporter(appContext, client)
}
