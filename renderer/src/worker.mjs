console.log("StarPage renderer worker skeleton started");

process.on("SIGINT", () => {
  console.log("StarPage renderer worker stopped");
  process.exit(0);
});
