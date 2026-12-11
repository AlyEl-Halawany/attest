import { useMemo, useState } from 'react';
import { ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import * as ImagePicker from 'expo-image-picker';
import { ActionButton, Field, Hairline, Label, Pill, Screen } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { persistDraft } from '../store/dataSlice';
import { runSync } from '../store/syncSlice';
import { clientId, enqueue, newOpId, nextClientSeq } from '../offline/queue';
import { api } from '../api/client';
import type { TemplateField, Value } from '../api/types';
import { color, font, space } from '../theme/tokens';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../navigation/types';

// The form renders from the template version the inspection was started
// against, not from the latest one: a site that changes its form does not
// rewrite the record a technician is halfway through.
export function FormScreen({ route, navigation }: NativeStackScreenProps<RootStackParamList, 'Form'>) {
  const dispatch = useAppDispatch();
  const inspection = useAppSelector((state) => state.data.drafts[route.params.inspectionId]);
  const templates = useAppSelector((state) => state.data.templates);
  const [photoState, setPhotoState] = useState<string | null>(null);

  const template = inspection ? templates[`${inspection.template.key}@${inspection.template.version}`] : undefined;

  const missing = useMemo(() => {
    if (!inspection || !template) return [];
    return template.fields
      .filter((field) => field.required)
      .filter((field) => {
        const value = inspection.values[field.key];
        if (!value) return true;
        return (
          value.text === undefined &&
          value.number === undefined &&
          value.bool === undefined &&
          value.choice === undefined &&
          !value.photos?.length &&
          value.signature === undefined &&
          value.geo === undefined
        );
      })
      .map((field) => field.key);
  }, [inspection, template]);

  if (!inspection || !template) {
    return (
      <Screen context="Inspection" title="Not on this device">
        <Text style={styles.note}>This draft is not cached here. Reload the list with a network.</Text>
      </Screen>
    );
  }

  // answer records a value locally and queues the operation that carries it.
  // The revision the device had is sent with it, which is how the server knows
  // whether another device got there first.
  const answer = async (field: TemplateField, value: Value) => {
    const device = await clientId();
    const baseFieldRev = inspection.field_rev?.[field.key] ?? 0;
    const next = {
      ...inspection,
      values: { ...inspection.values, [field.key]: { ...value, captured_at: new Date().toISOString() } },
      field_rev: { ...inspection.field_rev, [field.key]: baseFieldRev + 1 },
      rev: inspection.rev + 1,
      updated_at: new Date().toISOString(),
    };
    await dispatch(persistDraft(next));
    await enqueue({
      op_id: newOpId(),
      inspection_id: inspection.id,
      kind: 'value.set',
      client_id: device,
      client_seq: await nextClientSeq(),
      field_key: field.key,
      base_field_rev: baseFieldRev,
      value,
      occurred_at: new Date().toISOString(),
    });
  };

  const addPhoto = async (field: TemplateField) => {
    setPhotoState('Opening camera…');
    const permission = await ImagePicker.requestCameraPermissionsAsync();
    const result = permission.status === 'granted'
      ? await ImagePicker.launchCameraAsync({ quality: 0.6 })
      : await ImagePicker.launchImageLibraryAsync({ quality: 0.6 });
    if (result.canceled || !result.assets?.length) {
      setPhotoState(null);
      return;
    }
    const asset = result.assets[0];
    if (!asset) {
      setPhotoState(null);
      return;
    }
    try {
      setPhotoState('Uploading…');
      const photo = await api.uploadPhoto(inspection.id, field.key, {
        uri: asset.uri,
        name: asset.fileName ?? 'photo.jpg',
        type: asset.mimeType ?? 'image/jpeg',
      });
      await answer(field, { photos: [...(inspection.values[field.key]?.photos ?? []), photo.id] });
      setPhotoState('Attached.');
    } catch {
      // The bytes need a network; the answer does not get a fake photo id.
      setPhotoState('No network. The photo has to be uploaded before it can be attached.');
    }
  };

  const submit = async () => {
    const device = await clientId();
    await enqueue({
      op_id: newOpId(),
      inspection_id: inspection.id,
      kind: 'inspection.submitted',
      client_id: device,
      // A submission is the last thing the device does to this inspection, so
      // it carries the highest sequence the device has issued.
      client_seq: await nextClientSeq(),
      occurred_at: new Date().toISOString(),
    });
    await dispatch(runSync());
    navigation.navigate('Home');
  };

  return (
    <Screen context={`${template.key} v${template.version}`} title={template.title}>
      <ScrollView contentContainerStyle={styles.body}>
        <View style={styles.meta}>
          <Label>Revision</Label>
          <Text style={styles.metaValue}>{inspection.rev}</Text>
          <Label>Started</Label>
          <Text style={styles.metaValue}>
            {new Date(inspection.started_at ?? new Date().toISOString()).toLocaleString([], {
              month: 'short',
              day: 'numeric',
              hour: '2-digit',
              minute: '2-digit',
            })}
          </Text>
          <Label>Location</Label>
          <Text style={styles.metaValue}>
            {inspection.location ? `${inspection.location.lat.toFixed(4)}, ${inspection.location.lon.toFixed(4)}` : 'not recorded'}
          </Text>
        </View>
        <Hairline strong />

        {template.fields.map((field) => {
          const value = inspection.values[field.key];
          return (
            <View key={field.key} style={styles.fieldBlock}>
              <View style={styles.fieldHeader}>
                <Text style={styles.fieldLabel}>{field.label}</Text>
                {field.required ? <Pill text="required" tone={missing.includes(field.key) ? 'warn' : 'ok'} /> : null}
              </View>
              {field.help ? <Text style={styles.help}>{field.help}</Text> : null}

              {field.type === 'text' || field.type === 'signature' ? (
                <TextInput
                  defaultValue={value?.text ?? ''}
                  placeholder="Type the reading or note"
                  placeholderTextColor={color.inkFaint}
                  style={styles.input}
                  onEndEditing={(event) => void answer(field, { text: event.nativeEvent.text })}
                />
              ) : null}

              {field.type === 'number' ? (
                <TextInput
                  defaultValue={value?.number?.toString() ?? ''}
                  keyboardType="decimal-pad"
                  placeholder="0.0"
                  placeholderTextColor={color.inkFaint}
                  style={styles.input}
                  onEndEditing={(event) => {
                    const parsed = Number(event.nativeEvent.text);
                    if (Number.isFinite(parsed)) void answer(field, { number: parsed });
                  }}
                />
              ) : null}

              {field.type === 'bool' ? (
                <View style={styles.chips}>
                  {[true, false].map((option) => {
                    const selected = value?.bool === option;
                    return (
                      <Text
                        key={String(option)}
                        onPress={() => void answer(field, { bool: option })}
                        style={[styles.chip, selected ? styles.chipOn : null]}
                      >
                        {option ? 'YES' : 'NO'}
                      </Text>
                    );
                  })}
                </View>
              ) : null}

              {field.type === 'select' ? (
                <View style={styles.chips}>
                  {(field.options ?? []).map((option) => {
                    const selected = value?.choice === option;
                    return (
                      <Text
                        key={option}
                        onPress={() => void answer(field, { choice: option })}
                        style={[styles.chip, selected ? styles.chipOn : null]}
                      >
                        {option.toUpperCase()}
                      </Text>
                    );
                  })}
                </View>
              ) : null}

              {field.type === 'photo' ? (
                <View style={styles.photoBlock}>
                  <Text style={styles.metaValue}>{`${value?.photos?.length ?? 0} attached`}</Text>
                  <ActionButton title="Add photo" kind="ghost" onPress={() => void addPhoto(field)} />
                </View>
              ) : null}
            </View>
          );
        })}

        {photoState ? <Text style={styles.help}>{photoState}</Text> : null}
        <Hairline strong />
        <Text style={styles.help}>
          {missing.length === 0
            ? 'Every required field is answered. Submitting sends the record for review.'
            : `Still required: ${missing.join(', ')}`}
        </Text>
        <ActionButton title="Submit inspection" disabled={missing.length > 0} onPress={() => void submit()} />
        <ActionButton title="Back" kind="ghost" onPress={() => navigation.goBack()} />
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  body: { padding: space.lg, gap: space.lg, paddingBottom: space.xxl },
  meta: { gap: 2 },
  metaValue: { color: color.ink, fontSize: font.mono, fontVariant: ['tabular-nums'] },
  fieldBlock: { gap: space.sm, paddingVertical: space.sm },
  fieldHeader: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: space.sm },
  fieldLabel: { color: color.ink, fontSize: font.body, flexShrink: 1 },
  help: { color: color.inkFaint, fontSize: font.label + 1, lineHeight: 16 },
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: color.hairlineStrong,
    backgroundColor: color.surface,
    color: color.ink,
    paddingHorizontal: space.md,
    paddingVertical: space.sm + 2,
    fontSize: font.body,
  },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm },
  chip: {
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: color.hairlineStrong,
    color: color.inkMuted,
    paddingHorizontal: space.md,
    paddingVertical: space.sm,
    fontSize: font.label,
    letterSpacing: 1,
  },
  chipOn: { borderColor: color.accent, color: color.accent },
  photoBlock: { gap: space.sm },
  note: { color: color.inkFaint, fontSize: font.body, padding: space.lg },
});
