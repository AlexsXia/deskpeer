package top.syngnat.deskpeer.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import top.syngnat.deskpeer.AppViewModel
import top.syngnat.deskpeer.R
import top.syngnat.deskpeer.core.session.SessionPhase
import top.syngnat.deskpeer.ui.components.BootScreen
import top.syngnat.deskpeer.ui.screens.GuestCodeScreen
import top.syngnat.deskpeer.ui.screens.HomeScreen
import top.syngnat.deskpeer.ui.screens.SessionScreen
import top.syngnat.deskpeer.ui.screens.SettingsScreen
import top.syngnat.deskpeer.ui.screens.WelcomeScreen
import top.syngnat.deskpeer.ui.theme.Paper

private const val ROUTE_WELCOME = "welcome"
private const val ROUTE_HOME = "home"
private const val ROUTE_GUEST = "guest"
private const val ROUTE_SETTINGS = "settings"
private const val ROUTE_SESSION = "session"

@Composable
fun AppRoot(viewModel: AppViewModel) {
    val booting by remember(viewModel) {
        viewModel.uiState.map { it.booting }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(initialValue = viewModel.uiState.value.booting)
    val snackbar = remember { SnackbarHostState() }

    SessionNotificationEffect(viewModel)
    AppAlertsEffect(viewModel, snackbar)

    Box(Modifier.fillMaxSize().background(Paper)) {
        if (booting) {
            BootScreen(stringResource(R.string.boot_message))
        } else {
            AppNavigation(viewModel)
        }
        SnackbarHost(
            hostState = snackbar,
            modifier = Modifier.align(Alignment.BottomCenter).windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom)).padding(16.dp),
        )
    }
}

@Composable
private fun SessionNotificationEffect(viewModel: AppViewModel) {
    val hasSession by remember(viewModel) {
        viewModel.sessionState.map { it != null }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(initialValue = viewModel.sessionState.value != null)
    val context = LocalContext.current
    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    LaunchedEffect(hasSession) {
        if (hasSession && Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

@Composable
private fun AppAlertsEffect(
    viewModel: AppViewModel,
    snackbar: SnackbarHostState,
) {
    val error by remember(viewModel) {
        viewModel.uiState.map { it.error }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(initialValue = viewModel.uiState.value.error)
    val notice by remember(viewModel) {
        viewModel.uiState.map { it.notice }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(initialValue = viewModel.uiState.value.notice)
    val sessionWarning by remember(viewModel) {
        viewModel.sessionState.map { state ->
            state?.warning?.takeIf { state.phase != SessionPhase.CONNECTED }
        }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(
        initialValue = viewModel.sessionState.value?.let { s ->
            s.warning?.takeIf { s.phase != SessionPhase.CONNECTED }
        },
    )

    LaunchedEffect(error) {
        error?.let {
            snackbar.showSnackbar(it)
            viewModel.consumeError()
        }
    }
    LaunchedEffect(notice) {
        notice?.let {
            snackbar.showSnackbar(it)
            viewModel.consumeNotice()
        }
    }
    LaunchedEffect(sessionWarning) {
        sessionWarning?.let {
            snackbar.showSnackbar(it)
            viewModel.consumeSessionWarning()
        }
    }
}

@Composable
private fun AppNavigation(viewModel: AppViewModel) {
    val navController = rememberNavController()
    val startDestination = remember {
        if (viewModel.uiState.value.loggedIn) ROUTE_HOME else ROUTE_WELCOME
    }

    fun navigateToRoot(route: String) {
        val startId = navController.graph.startDestinationId
        navController.navigate(route) {
            if (startId != 0) {
                popUpTo(startId) { inclusive = true }
            } else {
                popUpTo(ROUTE_WELCOME) { inclusive = true }
            }
            launchSingleTop = true
        }
    }

    fun goHome() = navigateToRoot(ROUTE_HOME)
    fun goWelcome() = navigateToRoot(ROUTE_WELCOME)

    NavHost(navController = navController, startDestination = startDestination, modifier = Modifier.fillMaxSize()) {
        composable(ROUTE_WELCOME) {
            val uiState by viewModel.uiState.collectAsStateWithLifecycle()
            WelcomeScreen(
                uiState = uiState,
                onLogin = { email, password -> viewModel.login(email, password, onSuccess = ::goHome) },
                onRegister = { email, password -> viewModel.register(email, password, onSuccess = ::goHome) },
                onGuest = { navController.navigate(ROUTE_GUEST) { launchSingleTop = true } },
                onSaveServer = { url -> viewModel.saveServerUrl(url) { goWelcome() } },
            )
        }
        composable(ROUTE_HOME) {
            val uiState by viewModel.uiState.collectAsStateWithLifecycle()
            HomeScreen(
                uiState = uiState,
                onRefresh = viewModel::refreshDevices,
                onOpenGuest = { navController.navigate(ROUTE_GUEST) { launchSingleTop = true } },
                onOpenSettings = { navController.navigate(ROUTE_SETTINGS) { launchSingleTop = true } },
                onConnect = { device, pin ->
                    viewModel.connectDevice(device, pin) { navController.navigate(ROUTE_SESSION) { launchSingleTop = true } }
                },
            )
        }
        composable(ROUTE_GUEST) {
            val uiState by viewModel.uiState.collectAsStateWithLifecycle()
            GuestCodeScreen(
                uiState = uiState,
                onBack = { navController.popBackStack() },
                onConnect = { code ->
                    viewModel.joinGuest(code) {
                        viewModel.connectGuest {
                            navController.navigate(ROUTE_SESSION) { launchSingleTop = true }
                        }
                    }
                },
            )
        }
        composable(ROUTE_SETTINGS) {
            val uiState by viewModel.uiState.collectAsStateWithLifecycle()
            val updateState by viewModel.updateState.collectAsStateWithLifecycle()
            SettingsScreen(
                uiState = uiState,
                onBack = { navController.popBackStack() },
                onSaveServer = { url -> viewModel.saveServerUrl(url) { goWelcome() } },
                onSetForceTurn = viewModel::setForceTurn,
                onSetForceSoftwareDecode = viewModel::setForceSoftwareDecode,
                onSignOut = { viewModel.logout { goWelcome() } },
                updateState = updateState,
                onCheckUpdate = viewModel::checkForUpdates,
                onDownloadUpdate = viewModel::downloadUpdate,
                onInstallUpdate = viewModel::installUpdate,
                onOpenUpdateInstallSettings = viewModel::openUpdateInstallSettings,
            )
        }
        composable(ROUTE_SESSION) {
            val hasSession by remember(viewModel) {
                viewModel.sessionState.map { it != null }.distinctUntilChanged()
            }.collectAsStateWithLifecycle(initialValue = viewModel.sessionState.value != null)
            if (hasSession) {
                SessionScreen(
                    viewModel = viewModel,
                    onExit = {
                        val destination = if (viewModel.uiState.value.loggedIn) ROUTE_HOME else ROUTE_WELCOME
                        viewModel.leaveSession { navigateToRoot(destination) }
                    },
                )
            } else {
                LaunchedEffect(Unit) {
                    if (!navController.popBackStack()) {
                        if (viewModel.uiState.value.loggedIn) goHome() else goWelcome()
                    }
                }
            }
        }
    }
}
