import type { LabRecord } from '../types/labs'
import { labLabel } from './assessment'

export const isActiveLab = (lab: LabRecord) => lab.status !== 'stopped' && lab.status !== 'failed'

export function labRecordStatus(lab: LabRecord) {
  return lab.status === 'stopping' ? { label: 'Stopping', tone: 'warning' as const } : labLabel(lab.status)
}
