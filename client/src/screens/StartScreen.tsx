import { useState } from 'react';
import { StyleSheet, Text, TextInput, View } from 'react-native';
import * as Location from 'expo-location';
import { ActionButton, Field, Screen } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { loadTemplate, persistDraft } from '../store/dataSlice';
import { clientId, enqueue, newOpId } from '../offline/queue';
import type { Inspection } from '../api/types';
import { color, font, space } from '../theme/tokens';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../navigation/types';

// Starting an inspection is a local act: the device mints the id, stamps the
// location it has, and queues the start operation. Nothing here needs a
// network, which is the point.
export function StartScreen({ route, navigation }: NativeStackScreenProps<RootStackParamList, 'Start'>) {
  const dispatch = useAppDispatch();
  const { sites } = useAppSelector((state) => state.data);
  const site = sites.find((candidate) => candidate.id === route.params.siteId);
  const [assetId, setAssetId] = useState('');
  const [busy, setBusy] = useState(false);

  if (!site) {
    return (
      <Screen context="Start" title="Unknown site">
        <Text style={styles.note}>That site is not in the cached list. Reload with a network.</Text>
      </Screen>
    );
  }

  const start = async () => {
    setBusy(true);
    try {
      const template = await dispatch(loadTemplate({ key: site.template_key, version: 1 })).unwrap();
      const device = await clientId();
      const inspectionId = `insp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
      const now = new Date().toISOString();

      let location: { lat: number; lon: number; accuracy_m: number } | undefined;
      try {
        const permission = await Location.requestForegroundPermissionsAsync();
        if (permission.status === 'granted') {
          const fix = await Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.Balanced });
          location = { lat: fix.coords.latitude, lon: fix.coords.longitude, accuracy_m: fix.coords.accuracy ?? 0 };
        }
      } catch {
        // A missing fix must not stop an inspection.
      }

      const inspection: Inspection = {
        id: inspectionId,
        site_id: site.id,
        asset_id: assetId || undefined,
        template: { key: template.key, version: template.version },
        technician_id: '',
        status: 'draft',
        values: {},
        field_rev: {},
        rev: 1,
        started_at: now,
        updated_at: now,
        location,
      };

      await dispatch(persistDraft(inspection));
      await enqueue({
        op_id: newOpId(),
        inspection_id: inspectionId,
        kind: 'inspection.started',
        client_id: device,
        client_seq: 1,
        occurred_at: now,
        start: {
          site_id: site.id,
          asset_id: assetId || undefined,
          template_key: template.key,
          template_version: template.version,
          location,
        },
      });

      navigation.navigate('Form', { inspectionId });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Screen context={site.customer ?? 'Site'} title={site.name}>
      <View style={styles.body}>
        <Field label="Asset tag">
          <TextInput
            value={assetId}
            onChangeText={setAssetId}
            placeholder="EXT-0142 (optional)"
            placeholderTextColor={color.inkFaint}
            autoCapitalize="characters"
            style={styles.input}
          />
        </Field>
        <Text style={styles.note}>
          {`Form: ${site.template_key}. The inspection is created on this device and sent when there is a network.`}
        </Text>
        <ActionButton title={busy ? 'Starting' : 'Start inspection'} disabled={busy} onPress={() => void start()} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  body: { padding: space.lg, gap: space.xl },
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: color.hairlineStrong,
    backgroundColor: color.surface,
    color: color.ink,
    paddingHorizontal: space.md,
    paddingVertical: space.sm + 4,
    fontSize: font.body,
  },
  note: { color: color.inkFaint, fontSize: font.label + 1, lineHeight: 16, padding: space.lg },
});
