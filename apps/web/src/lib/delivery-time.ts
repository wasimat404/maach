/**
 * A length of time in minutes as hours and the minutes over, the way it is
 * said: 45 is 45 minutes, 75 is 1 hour 15, 120 is 2 hours.
 */
export function hoursAndMinutes(total: number): { hours: number; minutes: number } {
  const whole = Math.max(0, Math.round(total));
  return { hours: Math.floor(whole / 60), minutes: whole % 60 };
}
