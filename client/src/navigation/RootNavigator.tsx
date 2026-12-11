import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { SignInScreen } from '../screens/SignInScreen';
import { HomeScreen } from '../screens/HomeScreen';
import { StartScreen } from '../screens/StartScreen';
import { FormScreen } from '../screens/FormScreen';
import { InspectionScreen } from '../screens/InspectionScreen';
import { SyncScreen } from '../screens/SyncScreen';
import { useAppSelector } from '../store/hooks';
import { color } from '../theme/tokens';
import type { RootStackParamList } from './types';

const Stack = createNativeStackNavigator<RootStackParamList>();

export function RootNavigator() {
  const status = useAppSelector((state) => state.auth.status);

  return (
    <Stack.Navigator
      screenOptions={{ headerShown: false, contentStyle: { backgroundColor: color.base }, animation: 'fade' }}
    >
      {status === 'signedIn' ? (
        <>
          <Stack.Screen name="Home" component={HomeScreen} />
          <Stack.Screen name="Start" component={StartScreen} />
          <Stack.Screen name="Form" component={FormScreen} />
          <Stack.Screen name="Inspection" component={InspectionScreen} />
          <Stack.Screen name="Sync" component={SyncScreen} />
        </>
      ) : (
        <Stack.Screen name="SignIn" component={SignInScreen} />
      )}
    </Stack.Navigator>
  );
}
