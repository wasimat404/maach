import type { shopStatus as source } from "../en/shopStatus.ts";

export const shopStatus: typeof source = {
  open: "खुली",
  closed: "बंद",
  notTakingOrders: "अभी ऑर्डर नहीं ले रही",
  ratingFrom: (count) => `5 में से, ${count} समीक्षाओं से`,
  freeDelivery: "मुफ़्त डिलीवरी",
  delivery: (fee) => `डिलीवरी ${fee}`,
  freeAbove: (amount) => `${amount} से ऊपर मुफ़्त`,
  minOrder: (amount) => `न्यूनतम ऑर्डर ${amount}`,
  usually: (hours, minutes) =>
    hours === 0 ? `लगभग ${minutes} मिनट` : minutes === 0 ? `लगभग ${hours} घंटे` : `लगभग ${hours} घंटे ${minutes} मिनट`,
  usuallyDelivers: (shop, hours, minutes) =>
    `${shop} आम तौर पर ${
      hours === 0
        ? `लगभग ${minutes} मिनट`
        : minutes === 0
          ? `लगभग ${hours} घंटे`
          : `लगभग ${hours} घंटे ${minutes} मिनट`
    } में डिलीवरी करती है।`,
};
