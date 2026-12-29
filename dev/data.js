export const PASSWORD = "campfire-dev";

export const people = [
  { name: "maya", bio: "Runs the studio. Pottery, orders and the shop." },
  { name: "jonas", bio: "Website and photography." },
  { name: "priya", bio: "Glazes, kilns and the spring collection." },
  { name: "tomas", bio: "Markets, deliveries and the workshop." },
  { name: "ellen", bio: "Newsletter, social media and customer questions." },
];

export const team = {
  name: "Fernhill Pottery", shortCode: "FERN",
  description: "A small pottery studio. Plans the shop, the collections and the markets here.",
};

export const buckets = {
  shop: { title: "Online shop", icon: "globe", color: "amber", due: 16, assignee: "jonas",
    description: "Sell the full range online, with delivery and collection from the studio." },
  spring: { title: "Spring collection", icon: "leaf", color: "sand", due: 38, assignee: "priya",
    description: "Twelve pieces in three new glazes." },
  market: { title: "Winter market", icon: "tent", color: "rust", due: 5, assignee: "tomas",
    description: "A stall for three days, with stock, signs and card payments." },
  move: { title: "Workshop move", icon: "box", color: "stone", due: 52, assignee: "maya",
    description: "Move the kilns and shelves to the new workshop." },
  news: { title: "Monthly newsletter", icon: "chat", color: "sand", due: 11, assignee: "ellen",
    description: "One issue a month: new pieces, dates and studio news." },
  classes: { title: "Weekend classes", icon: "star", color: "stone", due: 74, assignee: "maya",
    description: "Beginner classes on Saturday mornings." },
};

export const tickets = [
  ["done", "Choose a name for the shop", "shop", 2, "maya"],
  ["done", "Book the market stall", "market", 1, "tomas"],
  ["done", "Measure the new workshop", "move", 3, "tomas"],
  ["done", "Sketch the spring pieces", "spring", 2, "priya"],
  ["done", "Collect newsletter sign-ups", "news", 3, "ellen"],
  ["done", "Compare delivery companies", "shop", 3, "jonas"],
  ["done", "Sign the workshop lease", "move", 1, "maya"],
  ["done", "Order clay for spring", "spring", 2, "priya"],
  ["done", "Order paper bags", "market", 4, "tomas"],
  ["done", "Pick the shop colours", "shop", 3, "jonas"],
  ["done", "Write the November issue", "news", 3, "ellen"],
  ["done", "Rent a card reader", "market", 2, "tomas"],
  ["done", "Set prices for the mugs", "shop", 2, "maya"],

  ["review", "Product photos for the mugs", "shop", 2, "jonas", 2],
  ["review", "Winter market price list", "market", 1, "ellen", 1],
  ["review", "Delivery and returns page", "shop", 3, "ellen", 6],

  ["doing", "Test the three spring glazes", "spring", 1, "priya", 3],
  ["doing", "Set up card payments", "shop", 1, "jonas", 4],
  ["doing", "Pack stock for the market", "market", 2, "tomas", 2],
  ["doing", "Write the January newsletter", "news", 3, "ellen", 8],

  ["todo", "Print signs for the stall", "market", 1, "tomas", 3],
  ["todo", "Fire the second batch of bowls", "spring", 2, "priya", 9],
  ["todo", "Add the vases to the shop", "shop", 2, "jonas", 12],
  ["todo", "Get quotes for moving the kilns", "move", 3, "maya", 14],
  ["todo", "Plan the first class", "classes", 3, "maya", 20],

  ["backlog", "Let customers collect from the studio", "shop", 2, "jonas"],
  ["backlog", "Take photos of the spring collection", "spring", 2, "jonas"],
  ["backlog", "Book an electrician for the kilns", "move", 2, "tomas", 28],
  ["backlog", "Write care instructions for each glaze", "spring", 3, "priya"],
  ["backlog", "Add gift cards to the shop", "shop", 3, null],
  ["backlog", "Decide the class size and price", "classes", 3, "maya"],
  ["backlog", "Order aprons for the classes", "classes", 4, null],
  ["backlog", "Update the address on the website", "move", 3, "ellen", 45],
  ["backlog", "Ask customers for reviews", "news", 4, "ellen"],
  ["backlog", "Design a stamp for the base", "spring", 4, "priya"],
  ["backlog", "Find a supplier for gift boxes", "shop", 3, "tomas"],
  ["backlog", "Plan shelves for the new workshop", "move", 3, "tomas"],
];

export const labels = {
  "Product photos for the mugs": ["photos"],
  "Take photos of the spring collection": ["photos"],
  "Set up card payments": ["website"],
  "Add the vases to the shop": ["website"],
  "Let customers collect from the studio": ["website"],
  "Add gift cards to the shop": ["website"],
  "Test the three spring glazes": ["glaze", "kiln"],
  "Fire the second batch of bowls": ["kiln"],
};

export const feature = {
  title: "Test the three spring glazes",
  image: "glaze-tests.png",
  description: (link) => `Fire one test tile of each glaze.

- [x] Honey
- [x] Oat
- [ ] Rust: again at 1220 °C

![Glaze test tiles](${link})`,
  comments: [
    ["maya", "Honey for the mugs, please."],
    ["priya", "Rust goes back in tonight."],
    ["jonas", "Can I have one of each for the photos?"],
  ],
};

export const code = {
  title: "Set up card payments",
  description: "Customers pay by card at checkout and get a receipt by email.",
  repo: "fern/shop",
  pulls: [
    [41, "Add the checkout page", "merged"],
    [44, "Take card payments", "open"],
    [46, "Send receipts by email", "draft"],
  ],
};

export const agent = {
  token: "assistant",
  prompt: "Turn my notes from today’s studio meeting into tickets.",
  tickets: [
    ["Order larger paper bags", "market", 3, "tomas"],
    ["Fix the tap in the glaze room", "move", 2, "tomas"],
    ["Choose dates for the spring classes", "classes", 3, "maya"],
    ["Reply to the school about a visit", "classes", 3, "ellen"],
    ["Email the gift shop about their order", "shop", 2, "ellen"],
  ],
  comment: ["Plan the first class", "From the meeting: eight places, starting in March."],
};

export const views = [
  { name: "My work", query: "assignee = me", pinBoard: true, pinBacklog: true },
  { name: "Due this week", query: "due <= +7d and completed = none", pinBoard: true, pinBacklog: true },
  { name: "Shop, high priority", query: 'bucket = "Online shop" and priority in (1, 2)', pinBoard: true, pinBacklog: true },
];
