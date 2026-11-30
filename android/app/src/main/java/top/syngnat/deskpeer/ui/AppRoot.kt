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
import top.syngnat.deskpeer.AppUiState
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
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val sessionState by viewModel.sessionState.collectAsStateWithLifecycle()
    val jpegFrame by viewModel.jpegFrame.collectAsStateWithLifecycle()
    val updateState by viewModel.updateState.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    val context = LocalContext.current
    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    LaunchedEffect(sessionState != null) {
        if (sessionState != null && Build.VERSION.SDK_INT >= 33 &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }


    LaunchedEffect(uiState.error) {
        uiState.error?.let {
            snackbar.showSnackbar(it)
            viewModel.consumeError()
        }
    }
    LaunchedEffect(uiState.notice) {
        uiState.notice?.let {
            snackbar.showSnackbar(it)
            viewModel.consumeNotice()
        }
    }
    LaunchedEffect(sessionState?.warning, sessionState?.phase) {
        val session = sessionState
        if (session?.warning != null && session.phase != SessionPhase.CONNECTED) {
            snackbar.showSnackbar(session.warning)
            viewModel.consumeSessionWarning()
        }
    }

    Box(Modifier.fillMaxSize().background(Paper)) {
        if (uiState.booting) {
            BootScreen(stringResource(R.string.boot_message))
        } else {
            AppNavigation(viewModel, uiState, sessionState, jpegFrame, updateState)
        }
        SnackbarHost(
            hostState = snackbar,
            modifier = Modifier.align(Alignment.BottomCenter).windowInsetsPadding(WindowInsets.navigationBars.only(WindowInsetsSides.Bottom)).padding(16.dp),
        )
    }
}

@Composable
private fun AppNavigation(
    viewModel: AppViewModel,
    uiState: AppUiState,
    sessionState: top.syngnat.deskpeer.core.session.SessionUiState?,
    jpegFrame: androidx.compose.ui.graphics.ImageBitmap?,
    updateState: top.syngnat.deskpeer.core.update.UpdateUiState,
) {
    val navController = rememberNavController()
    val startDestination = if (uiState.loggedIn) ROUTE_HOME else ROUTE_WELCOME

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
            WelcomeScreen(
                uiState = uiState,
                onLogin = { email, password -> viewModel.login(email, password, onSuccess = ::goHome) },
                onRegister = { email, password -> viewModel.register(email, password, onSuccess = ::goHome) },
                onGuest = { navController.navigate(ROUTE_GUEST) { launchSingleTop = true } },
                onSaveServer = { url -> viewModel.saveServerUrl(url) { goWelcome() } },
            )
        }
        composable(ROUTE_HOME) {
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
            SettingsScreen(
                uiState = uiState,
                onBack = { navController.popBackStack() },
                onSaveServer = { url -> viewModel.saveServerUrl(url) { goWelcome() } },
                onSignOut = { viewModel.logout { goWelcome() } },
                updateState = updateState,
                onCheckUpdate = viewModel::checkForUpdates,
                onDownloadUpdate = viewModel::downloadUpdate,
                onInstallUpdate = viewModel::installUpdate,
                onOpenUpdateInstallSettings = viewModel::openUpdateInstallSettings,
            )
        }
        composable(ROUTE_SESSION) {
            if (sessionState != null) {
                SessionScreen(
                    viewModel = viewModel,
                    state = sessionState,
                    jpeg = jpegFrame,
                    onExit = {
                        val destination = if (uiState.loggedIn) ROUTE_HOME else ROUTE_WELCOME
                        viewModel.leaveSession { navigateToRoot(destination) }
                    },
                )
            } else {
                LaunchedEffect(Unit) { if (!navController.popBackStack()) goHome() }
            }
        }
    }
}
