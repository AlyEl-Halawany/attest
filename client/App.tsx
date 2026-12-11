import { useEffect } from 'react';
import { StatusBar } from 'expo-status-bar';
import { NavigationContainer, DarkTheme } from '@react-navigation/native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { Provider } from 'react-redux';
import { RootNavigator } from './src/navigation/RootNavigator';
import { store } from './src/store';
import { restoreSession } from './src/store/authSlice';
import { color } from './src/theme/tokens';

const theme = {
  ...DarkTheme,
  colors: {
    ...DarkTheme.colors,
    background: color.base,
    card: color.base,
    text: color.ink,
    border: color.hairline,
    primary: color.accent,
  },
};

export function App() {
  useEffect(() => {
    void store.dispatch(restoreSession());
  }, []);

  return (
    <Provider store={store}>
      <SafeAreaProvider>
        <NavigationContainer theme={theme}>
          <StatusBar style="light" />
          <RootNavigator />
        </NavigationContainer>
      </SafeAreaProvider>
    </Provider>
  );
}
